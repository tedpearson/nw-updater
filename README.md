# nw-updater
Update account balances in [YNAB](https://www.ynab.com/), or [Actual Budget](https://actualbudget.org/), by
getting current account balances from [SimpleFin](https://beta-bridge.simplefin.org/).
YNAB is updated using the YNAB API via [ynab.go](https://github.com/brunomvsouza/ynab.go).
Actual Budget is updated using the [Actual CLI](https://actualbudget.org/docs/api/cli), which has to be installed
as `actual`. Use the same version of the CLI as your Actual server.

## Configuring
- Rename config.yaml.example to config.yaml, and add your own credentials and account names.
  - Create a file named `.passphrase` containing the passphrase to use to encrypt your passwords.
  - Use openssl to encrypt your passwords like this: `echo -n "account_password" | openssl aes-256-cbc -a -md SHA256`.
    You will enter your encryption passphrase after entering the command.
  - To create an Actual API key, follow the [Actual documentation](https://actualbudget.org/docs/api/#api-keys).
    It doesn't need permission for bank sync.
  - To create a YNAB personal access token, follow the [YNAB documentation](https://api.ynab.com/#authentication-overview).

## Trying it out
Run with `--dry-run` to print the balance updates without making them.
