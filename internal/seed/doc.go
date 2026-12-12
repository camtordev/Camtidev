// Package seed prepares the data of the sandbox (step 6 of the pipeline): it runs the seeders of
// the project, or the seed commands of config.yml instead (HU-DAT-02), and creates one test user
// per role with the mechanism of the framework, so the user gets the framework's own password hash
// (HU-DAT-04).
//
// Framework knowledge lives in small adapters (adapter.go); the declarative adapters/ folder replaces
// them later. Synthetic data (HU-DAT-03) and the template database (HU-DAT-05) are not part of the
// MVP.
package seed
