package sandbox

import (
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Components of the sandbox that stand in for external services. The proxy of the simulators forwards the real hosts
// of the providers to them (HU-SIM-02, HU-SIM-05).
const (
	// OIDCService is the login provider simulator and OIDCPort the port it listens on.
	OIDCService = "oidc"
	OIDCPort    = 8080
	// S3Service is the S3 compatible storage and S3Port the port it listens on.
	S3Service = "s3"
	S3Port    = 9090
	// S3Bucket is the bucket created at start.
	S3Bucket = "app"

	// TestUserEmail is the email of the test user every simulated login returns (CA-SIM-02.3).
	TestUserEmail = "usuario.prueba@example.test"
)

const (
	imageOIDC = "ghcr.io/navikt/mock-oauth2-server:2.3.0@sha256:" +
		"dfcc1b60abe7414d2754767fceaec62a5dc79a10e543804069f69287b277e314"
	imageS3 = "adobe/s3mock:5.2.3@sha256:ab01a6946750f451ca215a47e91030695b260e4003b8a5a6201d25029b8fca92"

	// oidcConfig makes the server log anyone in without a form and return the known test user.
	oidcConfig = `{"interactiveLogin":false,"tokenCallbacks":[{"issuerId":"default","requestMappings":[` +
		`{"requestParam":"grant_type","match":"*","claims":{"sub":"usuario-prueba","email":"` + TestUserEmail + `",` +
		`"email_verified":true,"name":"Usuario de Prueba","given_name":"Usuario","family_name":"de Prueba",` +
		// The names that the APIs of GitHub and Microsoft give to the same data.
		`"id":"1001","login":"usuario-prueba","displayName":"Usuario de Prueba","mail":"` + TestUserEmail + `",` +
		`"userPrincipalName":"` + TestUserEmail + `","avatar_url":"` + testUserPicture + `","picture":"` +
		testUserPicture + `"}}]}]}`

	// testUserPicture is an address of the provider without an image; the applications only need it to be there.
	testUserPicture = "https://accounts.google.com/default/picture.png"
)

// OIDCSimulator returns the login provider simulator (navikt/mock-oauth2-server).
func OIDCSimulator() recipe.Service {
	return recipe.Service{Name: OIDCService, Kind: recipe.KindOther, Engine: "mock-oauth2-server",
		Image: imageOIDC, Port: OIDCPort, Env: map[string]string{"JSON_CONFIG": oidcConfig}}
}

// S3Storage returns the local S3 compatible storage (adobe/S3Mock).
func S3Storage() recipe.Service {
	return recipe.Service{Name: S3Service, Kind: recipe.KindOther, Engine: "s3mock", Image: imageS3, Port: S3Port,
		Env: map[string]string{"COM_ADOBE_TESTING_S3MOCK_STORE_INITIAL_BUCKETS": S3Bucket}}
}

// simulatedVars points the variables of .env.example that configure a login provider or an S3 endpoint to the
// components of the sandbox. Only variables the project already declares are changed.
func simulatedVars(vars map[string]string, rc recipe.Recipe) {
	for _, s := range rc.Services {
		switch s.Name {
		case OIDCService:
			issuer := "http://" + OIDCService + ":8080/default"
			setIfPresent(vars, issuer, "OIDC_ISSUER", "OIDC_ISSUER_URL", "OAUTH_ISSUER", "JWT_ISSUER_URI",
				"SPRING_SECURITY_OAUTH2_CLIENT_PROVIDER_OIDC_ISSUER_URI")
			for k := range vars {
				if isProviderCredential(k) {
					vars[k] = "bunji-simulated"
				}
			}
		case S3Service:
			for _, k := range []string{"AWS_ENDPOINT", "AWS_URL", "AWS_ENDPOINT_URL", "AWS_ENDPOINT_URL_S3",
				"S3_ENDPOINT", "MINIO_ENDPOINT"} {
				setIfPresent(vars, storageAddress(vars[k]), k)
			}
			setIfPresent(vars, strconv.Itoa(S3Port), "MINIO_PORT", "S3_PORT")
			setIfPresent(vars, "false", "MINIO_USE_SSL", "S3_USE_SSL")
			setIfPresent(vars, "true", "AWS_USE_PATH_STYLE_ENDPOINT", "S3_FORCE_PATH_STYLE")
			setIfPresent(vars, "bunji", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY")
			setIfPresent(vars, S3Bucket, "AWS_BUCKET", "S3_BUCKET")
		}
	}
}

// storageAddress returns the address of the storage with the form of the one of the example: a whole one, a name with
// its port, or only the name when the port goes in another variable.
func storageAddress(example string) string {
	address := S3Service + ":" + strconv.Itoa(S3Port)
	switch {
	case example == "" || strings.Contains(example, "://"):
		return "http://" + address
	case strings.Contains(example, ":"):
		return address
	}
	return S3Service
}

func setIfPresent(vars map[string]string, value string, keys ...string) {
	for _, k := range keys {
		if has(vars, k) {
			vars[k] = value
		}
	}
}

func isProviderCredential(k string) bool {
	for _, p := range []string{"GOOGLE_", "GITHUB_", "MICROSOFT_", "AZURE_AD_", "OIDC_"} {
		if strings.HasPrefix(k, p) && (strings.HasSuffix(k, "_CLIENT_ID") || strings.HasSuffix(k, "_CLIENT_SECRET")) {
			return true
		}
	}
	return false
}
