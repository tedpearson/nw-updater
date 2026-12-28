package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	. "github.com/tedpearson/nw-updater/v2/common"
	"github.com/tedpearson/nw-updater/v2/crypto"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"
)

// actualCommand is the official Actual Budget cli, from the @actual-app/cli npm package.
const actualCommand = "actual"

// actualTimeout limits how long a single cli command can take.
const actualTimeout = 5 * time.Minute

// ActualBudgetConfig holds the configuration for connecting to the Actual Budget server.
type ActualBudgetConfig struct {
	EncryptedApiKey string `yaml:"encrypted_api_key"`
	ServerUrl       string `yaml:"server_url"`
	SyncId          string `yaml:"sync_id"`
}

// ActualBudget is used to interact with Actual Budget through its cli.
type ActualBudget struct {
	ApiKey  string
	DataDir string
	ActualBudgetConfig
}

// ABAccount is the JSON representation of an Actual Budget account
type ABAccount struct {
	Id        string `json:"id"`
	Name      string `json:"name"`
	OffBudget bool   `json:"offbudget"`
	Closed    bool   `json:"closed"`
	Balance   int64  `json:"balance"`
}

// ABTransaction is the JSON representation of a transaction in Actual Budget
type ABTransaction struct {
	Amount    int64  `json:"amount"`
	PayeeName string `json:"payee_name"`
	Date      string `json:"date"`
	Cleared   bool   `json:"cleared"`
	Notes     string `json:"notes"`
}

// NewActualBudget creates an ActualBudget with a new, empty data directory for the cli's copy of the budget.
// The directory isn't reused between runs because an api key stops working once the copy is a week old:
// https://github.com/actualbudget/actual/issues/10062. Call Close to remove it.
func NewActualBudget(config ActualBudgetConfig, decryptor crypto.OpenSslDecryptor) (*ActualBudget, error) {
	if config.ServerUrl == "" || config.SyncId == "" || config.EncryptedApiKey == "" {
		return nil, errors.New("invalid config file: actual needs server_url, sync_id and encrypted_api_key")
	}
	apiKey := decryptor.Decrypt(config.EncryptedApiKey)
	dataDir, err := os.MkdirTemp("", "nw-updater-actual-")
	if err != nil {
		return nil, fmt.Errorf("error creating actual data dir: %w", err)
	}
	return &ActualBudget{
		ApiKey:             apiKey,
		DataDir:            dataDir,
		ActualBudgetConfig: config,
	}, nil
}

// Close removes the data directory.
func (a *ActualBudget) Close() {
	if err := os.RemoveAll(a.DataDir); err != nil {
		fmt.Printf("Error removing actual data dir: %s\n", err)
	}
}

// UpdateBalances takes a map of Actual account names to balances and creates
// adjustment transactions in those accounts to make the account balances match.
// If dryRun is true, it only prints the adjustments.
func (a *ActualBudget) UpdateBalances(balances map[string]AccountBalance, dryRun bool) error {
	fmt.Println("Getting accounts from Actual Budget...")
	accounts, err := a.GetAccounts()
	if err != nil {
		return err
	}
	fmt.Println("Updating balances in Actual Budget...")
	for _, account := range accounts {
		if balance, ok := balances[account.Name]; ok {
			err = a.updateBalance(account, balance, dryRun)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// updateBalance updates the balance of an Actual account to match the provided balance as of the balance date.
func (a *ActualBudget) updateBalance(account ABAccount, balance AccountBalance, dryRun bool) error {
	newBalance := balance.Balance
	if account.Balance == newBalance {
		fmt.Printf("Account balance has not changed for '%s': ($%.2f)\n", account.Name, float64(newBalance)/100.0)
		return nil
	}
	// balances differ
	difference := newBalance - account.Balance
	transactionDate := balance.BalanceDate.Format(time.DateOnly)
	verb := "Would update"
	if !dryRun {
		verb = "Updated"
		transactions, err := json.Marshal([]ABTransaction{{
			Amount:    difference,
			PayeeName: "Market Changes",
			Date:      transactionDate,
			Cleared:   true,
			Notes:     "Entered automatically by nw-updater",
		}})
		if err != nil {
			return fmt.Errorf("error encoding transaction: %w", err)
		}
		_, err = a.run("transactions", "add", "--account", account.Id, "--data", string(transactions))
		if err != nil {
			return fmt.Errorf("error creating transaction for account '%s': %w", account.Name, err)
		}
	}
	sign := "+"
	if difference < 0 {
		sign = "-"
	}
	fmt.Printf("%s '%s' to $%.2f as of %s ($%s%.2f)\n", verb,
		account.Name, float64(newBalance)/100.0, transactionDate, sign, math.Abs(float64(difference))/100.0)
	return nil
}

// GetAccounts returns a list of all open accounts in the budget, with their balances.
func (a *ActualBudget) GetAccounts() ([]ABAccount, error) {
	output, err := a.run("accounts", "list")
	if err != nil {
		return nil, fmt.Errorf("error getting accounts: %w", err)
	}
	var accounts []ABAccount
	err = json.Unmarshal(output, &accounts)
	if err != nil {
		return nil, fmt.Errorf("error decoding accounts: %w", err)
	}
	return accounts, nil
}

// run runs an Actual cli command and returns its stdout.
func (a *ActualBudget) run(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), actualTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, actualCommand, args...)
	// the cli looks for config files from the working directory up, so don't run it from ours
	cmd.Dir = a.DataDir
	cmd.Env = a.environment()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		if ctx.Err() != nil {
			// say that it timed out, instead of "signal: killed"
			err = ctx.Err()
		}
		return nil, fmt.Errorf("actual %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// environment returns the environment for the cli. The api key is passed here to keep it out of the process list.
// Inherited ACTUAL_ variables are dropped, since some of them take priority over the ones set here.
func (a *ActualBudget) environment() []string {
	var env []string
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "ACTUAL_") {
			env = append(env, variable)
		}
	}
	return append(env,
		"ACTUAL_SERVER_URL="+a.ServerUrl,
		"ACTUAL_SYNC_ID="+a.SyncId,
		"ACTUAL_SESSION_TOKEN="+a.ApiKey,
		"ACTUAL_DATA_DIR="+a.DataDir,
	)
}
