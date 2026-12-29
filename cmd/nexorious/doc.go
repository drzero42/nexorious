// Command nexorious is the Nexorious server binary. Its commands:
//
//   - serve starts the HTTP server, the River workers and the periodic
//     scheduler (see serve.go for the wiring of every component).
//   - migrate runs pending migrations and exits (migrate status only reports);
//     for an init container or a one-shot upgrade step.
//   - restore replaces the database with a backup, without a running server, and
//     leaves it at the backup's migration version (restore.go).
//   - ensure-db-role makes the DATABASE_URL role an unprivileged owner of the
//     database (internal/dbrole), connecting as a superuser.
//   - reset-password resets a user's password directly in the database.
//   - reset-2fa turns a user's Two-factor sign-in off directly in the database.
//   - version prints the build version.
//
// Commands that need direct database access live here; everything a user does
// against a running server belongs in nexctl (cmd/nexctl).
//
// serve wires the app state machine (internal/migrate) to the rest: River is
// started in one place only, the start gate (river_gate.go), once the state is
// Ready, setup is no longer pending and the Job lifecycle's recovery has run; a backup restore switches the
// gate and the database probe off for good and ends by restarting the process
// (restart.go). On SIGTERM or SIGINT, shutdown lets running River jobs finish,
// up to a drain timeout, then cancels them. While migrate or serve --migrate
// runs migrations, the first signal stops the run instead
// (migrationSignalContext): it is reported as interrupted, and the process
// exits on its own if the run has not returned within a few seconds. pprof (pprof.go) is off by default
// and should bind loopback only.
package main
