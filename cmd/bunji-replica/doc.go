// Command bunji-replica is the replica server: it serves the application of the dev through a
// reverse proxy with the agent widget and guards the access with revocable tokens.
//
//	bunji-replica serve --model <dir> --upstream <url> --listen <addr> --config <replica.yml>
//	bunji-replica token create|list|revoke --config <replica.yml>
//
// The API key of the LLM is read only from the environment variable named in the configuration;
// without it the replica works and the agent says that it is not available.
package main
