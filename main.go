/*
nw-updater syncs investment account balances into [YNAB] or [Actual Budget].

It fetches balances from [SimpleFin], maps them to accounts in the destination, then creates adjustment
transactions there. Actual Budget is updated through the [Actual CLI], which has to be
installed as `actual`.

Usage:

	nw-updater [flags] [command]

Flags:

	--config config_file
		Config file containing SimpleFin, mapping, and destination settings. Defaults to config.yaml.

	--passphrase-file file
		File containing passphrase used to decrypt encrypted values in the config file.

	--dry-run
		Print the balance updates without making them. Only applies when run without a command.

	--version
		Print the version and exit.

Commands:

	simplefin-auth
		Authenticat with SimpleFin and save the generated access URL.
		Args:
			--token value  SimpleFin setup token (required)

	setup
		Interactively map SimpleFin accounts to Actual Budget accounts and write mapping.yaml.
		Args:
			none

[YNAB]: https://www.ynab.com/
[Actual Budget]: https://actualbudget.org/
[Actual CLI]: https://actualbudget.org/docs/api/cli
[SimpleFin]: https://beta-bridge.simplefin.org/
*/
package main

import (
	"flag"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/tedpearson/nw-updater/v2/crypto"
)

// Config contains the fields read from the config.yaml file.
type Config struct {
	AccountMappings map[string]string   `yaml:"account_mappings"`
	SimpleFin       *SimpleFin          `yaml:"simplefin"`
	YnabConfig      *YnabConfig         `yaml:"ynab"`
	ActualConfig    *ActualBudgetConfig `yaml:"actual"`
	EmailConfig     EmailConfig         `yaml:"email"`
}

func main() {
	configFlag := flag.String("config", "config.yaml", "Config file")
	passphraseFileFlag := flag.String("passphrase-file", ".passphrase",
		"File containing passphrase to decrypt passwords in config file")
	dryRunFlag := flag.Bool("dry-run", false, "Print the balance updates without making them")
	versionFlag := flag.Bool("version", false, "Print the version and exit")
	flag.Parse()
	if *versionFlag {
		fmt.Println(versionInfo())
		return
	}
	// read config
	file, err := os.ReadFile(*configFlag)
	if err != nil {
		panic(err)
	}
	var config Config
	err = yaml.Unmarshal(file, &config)
	file = nil
	if err != nil {
		panic(err)
	}

	decryptor := crypto.NewOpenSslDecryptor(*passphraseFileFlag)
	args := flag.Args()
	if len(args) > 0 {
		if *dryRunFlag {
			fmt.Println("--dry-run can't be used with a command")
			os.Exit(2)
		}
		switch args[0] {
		case "simplefin-auth":
			err = SimpleFinAuthMain(args[1:], *config.SimpleFin)
		case "setup":
			err = SimpleFinSetupMain(config, *configFlag, decryptor)
		default:
			panic("unsupported command: " + args[0])
		}
	} else {
		err = StandardMain(config, decryptor, *dryRunFlag)
	}
	if err != nil && *dryRunFlag {
		fmt.Printf("Error: %s\n", err)
		os.Exit(1)
	}
	if err != nil {
		err = Email(config.EmailConfig, decryptor, err)
		if err != nil {
			fmt.Printf("Error sending email with error: %s", err)
		}
		os.Exit(1)
	}
}

// StandardMain is the main function responsible for updating balances, fetching from SimpleFin
// and updating YNAB and/or Actual Budget. If dryRun is true, it only prints the updates.
func StandardMain(config Config, decryptor crypto.OpenSslDecryptor, dryRun bool) error {
	if config.SimpleFin == nil {
		return fmt.Errorf("error, invalid config file: simplefin is not configured")
	}
	if config.ActualConfig == nil && config.YnabConfig == nil {
		return fmt.Errorf("error, invalid config file: neither actual nor ynab is configured")
	}
	balances, err := config.SimpleFin.GetBalances(config.AccountMappings)
	if err != nil {
		return err
	}
	if config.ActualConfig != nil {
		actualBudget, err := NewActualBudget(*config.ActualConfig, decryptor)
		if err != nil {
			return err
		}
		defer actualBudget.Close()
		err = actualBudget.UpdateBalances(balances, dryRun)
		if err != nil {
			return err
		}
	}
	if config.YnabConfig != nil {
		err := YnabUpdateBalances(balances, *config.YnabConfig, decryptor, dryRun)
		if err != nil {
			return fmt.Errorf("error updating ynab balances: %w", err)
		}
	}
	return nil
}

// SimpleFinAuthMain authenticates with SimpleFin and saves the access URL to a file.
func SimpleFinAuthMain(args []string, sf SimpleFin) error {
	fs := flag.NewFlagSet("nw-updater simplefin-auth", flag.ExitOnError)
	token := fs.String("token", "", "The token to authenticate with")
	_ = fs.Parse(args)
	return sf.Authenticate(*token)
}

// SimpleFinSetupMain runs the interactive setup process for SimpleFin.
func SimpleFinSetupMain(config Config, configFile string, decryptor crypto.OpenSslDecryptor) error {
	sf := *config.SimpleFin
	ab, err := NewActualBudget(*config.ActualConfig, decryptor)
	if err != nil {
		return err
	}
	defer ab.Close()
	return Setup(sf, ab, config, configFile)
}
