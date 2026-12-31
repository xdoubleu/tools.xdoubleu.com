//nolint:mnd //no magic number
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// ProdEnv is the production environment name.
const ProdEnv string = "production"

// TestEnv is the test environment name.
const TestEnv string = "test"

// DevEnv is the development environment name.
const DevEnv string = "development"

// RoleWeb serves requests and runs the light jobs; RoleWorkers runs only the
// memory-heavy jobs (books figure analysis, KEPUB conversion, trains import).
const (
	RoleWeb     string = "web"
	RoleWorkers string = "workers"
)

// IsWorkers reports whether this process runs the workers role.
func (c Config) IsWorkers() bool { return c.Role == RoleWorkers }

type Config struct {
	Env string
	// Role selects what this process runs: RoleWeb (default) or RoleWorkers.
	Role          string
	Port          int
	Throttle      bool
	WebURL        string
	APIURL        string
	SentryDsn     string
	SampleRate    float64
	AccessExpiry  string
	RefreshExpiry string
	AuthCacheTTL  int // seconds; 0 disables the per-token user cache
	DBDsn         string
	// DBMaxConns caps this process's pgx pool. Old and new containers of both
	// roles overlap during a deploy, so 2×(web+workers) must stay well under
	// Postgres' max_connections (100).
	DBMaxConns int
	// TodosDBDsn is Todos' own database, where its tools work. Empty, as in
	// development and tests: this server's.
	TodosDBDsn string
	// GamesDBDsn is the same for Games, where Taste reads too.
	GamesDBDsn string
	// MoviesDBDsn is the same for Movies.
	MoviesDBDsn string
	// FoodDBDsn is the same for Food.
	FoodDBDsn string
	// FeedsDBDsn is the same for Feeds.
	FeedsDBDsn string
	// BooksDBDsn is the same for Books.
	BooksDBDsn string
	// LearningPathsDBDsn is the same for Learning paths.
	LearningPathsDBDsn string
	// TasteDBDsn is the same for Taste.
	TasteDBDsn string
	// FamilyAddress is where the tools of Movies, Food and Taste ask Family who
	// someone shares with, each with the key that its app has there.
	FamilyAddress, MoviesFamilyKey, FoodFamilyKey, TasteFamilyKey string
	// ConnectionsAddress and GamesConnectionsKey let Games ask Connections for
	// someone's Steam account.
	ConnectionsAddress, GamesConnectionsKey string
	// TodosAddress is where Learning paths asks Todos for reminders, with its key.
	TodosAddress, LearningPathsTodosKey string
	// BooksAddress and FeedsAddress are where Learning paths asks them.
	BooksAddress, FeedsAddress                   string
	LearningPathsBooksKey, LearningPathsFeedsKey string
	Release                                      string
	// JWTSecret signs local session access-token JWTs.
	JWTSecret string
	// OAuthHMACSecret keys the embedded OAuth 2.1 server's HMAC token strategy.
	OAuthHMACSecret string
	// OAuthOIDCPrivateKey is a PEM RSA key signing OIDC ID tokens (public half at
	// /oauth2/jwks). Empty in dev: an ephemeral key is generated per restart.
	OAuthOIDCPrivateKey string
	// OAuthRoutinesClientSecret is the static "routines" machine client's
	// secret, reconciled on startup. Empty disables the client.
	OAuthRoutinesClientSecret string
	// AuthIssuer is this api's OAuth 2.1 issuer URL. Defaults to APIURL.
	AuthIssuer string
	// PocketIDIssuer is where people sign in with Pocket ID, as the public client
	// PocketIDClientID. Empty turns that off.
	PocketIDIssuer   string
	PocketIDClientID string
	// MCPGatewayKey proves that a request to the MCP address comes from the gateway.
	// Empty closes that way in.
	MCPGatewayKey   string
	SteamAPIKey     string
	HardcoverAPIKey string
	// TMDBAPIKey is a TMDB API Read Access Token. Empty disables movies search.
	TMDBAPIKey string
	// OpenRouterAPIKey powers the taste app's LLM stages; empty disables them.
	// TasteGeneratorModel writes the profile and proposes and scores picks.
	OpenRouterAPIKey    string
	TasteGeneratorModel string

	R2AccountID   string
	R2Endpoint    string
	R2AccessKeyID string
	R2SecretKey   string
	R2Bucket      string

	// App-level OAuth client credentials for the observability integrations; the
	// connections themselves live in global.oauth_connections.
	GithubOAuthClientID     string
	GithubOAuthClientSecret string
	// FactoryGitHubAppID and FactoryGitHubAppKey are the "factory" GitHub App's id and
	// PEM private key. Both empty turns pushing and PRs off.
	FactoryGitHubAppID  string
	FactoryGitHubAppKey string
	// FactoryGitHubWebhookSecret signs the App's webhook deliveries. Empty turns
	// the webhook endpoint off; the poll still moves merged tasks.
	FactoryGitHubWebhookSecret string
	// FactorySlackWebhookURL is the Slack incoming webhook the factory posts job
	// outcomes to. Empty, or not https, turns the notifications off.
	FactorySlackWebhookURL string
	// FactoryAlertWebhookSecret signs the alert deliveries to
	// POST /factory/routine-trigger. Empty turns the endpoint off.
	FactoryAlertWebhookSecret string
	// SentryHookSecret is the Sentry integration's client secret, which signs its
	// webhook deliveries to the same endpoint. Empty answers them 401.
	SentryHookSecret string
	// FactorySlackBotToken and FactorySlackChannel are the Slack app (chat:write)
	// and channel id that critical alerts and their progress post to. Either empty
	// keeps the incoming webhook.
	FactorySlackBotToken    string
	FactorySlackChannel     string
	SentryOAuthClientID     string
	SentryOAuthClientSecret string
	// TodoistOAuthClientID/Secret: per-user connections live in
	// learningpaths.oauth_connections.
	TodoistOAuthClientID     string
	TodoistOAuthClientSecret string
	// EncryptionKey is a base64 32-byte AES-256 key for OAuth tokens at rest.
	EncryptionKey string

	// Resend sender for notification emails; NotifyEmailTo is the admin address.
	ResendAPIKey  string
	EmailFrom     string
	NotifyEmailTo string

	// Email-relay newsletter feeds: EmailInboundDomain builds the
	// "reading+<token>@domain" alias, EmailInboundSecret verifies the Resend
	// webhook. Either empty disables the feature.
	EmailInboundDomain string
	EmailInboundSecret string

	// PrometheusURL is Prometheus's internal HTTP API base, used by prom_query
	// and get_alerts.
	PrometheusURL string
	// ObservabilityIngestSecret is the bearer token GET /metrics requires, which
	// Prometheus sends; empty leaves /metrics open (the api is the root service,
	// so it is reachable through kamal-proxy). Never reuse it for user-facing auth.
	ObservabilityIngestSecret string

	// WebDir is web's build output (web/dist). Empty disables serving the web
	// app (local development runs the Vite dev server instead).
	WebDir string
	// SentryDsnWeb, PostHogKey and PostHogHost reach the browser through
	// /env.js; they ship in the bundle's runtime config anyway.
	SentryDsnWeb string
	PostHogKey   string
	PostHogHost  string
	// KoboGatewayRelease is the bundled kobo-gateway's release; it can lag
	// Release when its build cache-hit.
	KoboGatewayRelease string
	// OfflineDisabled serves a service worker that clears its caches and
	// unregisters itself.
	OfflineDisabled bool
}

type parser struct {
	logger *slog.Logger
}

const errorMessage = "can't convert env var '%s' with value '%s' to %s"

// newParser loads env vars, including from a .env file.
// factory reads the factory's integrations: the GitHub App and the Slack webhook.
func (c parser) factory(cfg *Config) {
	cfg.FactoryGitHubAppID = c.envStr("FACTORY_GITHUB_APP_ID", "")
	cfg.FactoryGitHubAppKey = c.envSecret("FACTORY_GITHUB_APP_PRIVATE_KEY", "")
	cfg.FactoryGitHubWebhookSecret = c.envSecret("FACTORY_GITHUB_WEBHOOK_SECRET", "")
	cfg.FactorySlackWebhookURL = c.envSecret("FACTORY_SLACK_WEBHOOK_URL", "")
	cfg.FactoryAlertWebhookSecret = c.envSecret("FACTORY_ALERT_WEBHOOK_SECRET", "")
	cfg.SentryHookSecret = c.envSecret("SENTRY_HOOK_SECRET", "")
	cfg.FactorySlackBotToken = c.envSecret("FACTORY_SLACK_BOT_TOKEN", "")
	cfg.FactorySlackChannel = c.envSecret("FACTORY_SLACK_CHANNEL", "")
}

func newParser(logger *slog.Logger) parser {
	_ = godotenv.Load()

	return parser{
		logger: logger,
	}
}

func (c parser) baseEnv(key string) string {
	value, exists := os.LookupEnv(key)
	if !exists {
		return ""
	}

	return value
}

func (c parser) logValue(valType, key, value string) {
	c.logger.Info(
		fmt.Sprintf("loaded env var '%s'='%s' with type '%s'", key, value, valType),
	)
}

func (c parser) envStr(key string, defaultValue string) string {
	value := c.baseEnv(key)
	if len(value) == 0 {
		value = defaultValue
	}

	c.logValue("string", key, value)
	return value
}

// envSecret is envStr that never logs the value.
func (c parser) envSecret(key string, defaultValue string) string {
	value := c.baseEnv(key)
	if len(value) == 0 {
		value = defaultValue
	}

	masked := "<unset>"
	if len(value) > 0 {
		masked = "<redacted>"
	}
	c.logger.Info(
		fmt.Sprintf("loaded env var '%s'='%s' with type 'string'", key, masked),
	)
	return value
}

func (c parser) envInt(key string, defaultValue int) int {
	value := defaultValue

	strVal := c.baseEnv(key)
	if len(strVal) != 0 {
		intVal, err := strconv.Atoi(strVal)
		if err != nil {
			panic(fmt.Sprintf(errorMessage, key, strVal, "int"))
		}
		value = intVal
	}

	c.logValue("int", key, strconv.Itoa(value))
	return value
}

func (c parser) envFloat(key string, defaultValue float64) float64 {
	value := defaultValue

	strVal := c.baseEnv(key)
	if len(strVal) != 0 {
		floatVal, err := strconv.ParseFloat(strVal, 64)
		if err != nil {
			panic(fmt.Sprintf(errorMessage, key, strVal, "float64"))
		}
		value = floatVal
	}

	c.logValue("float64", key, fmt.Sprintf("%.2f", value))
	return value
}

func (c parser) envBool(key string, defaultValue bool) bool {
	value := defaultValue

	strVal := c.baseEnv(key)
	if len(strVal) != 0 {
		boolVal, err := strconv.ParseBool(strVal)
		if err != nil {
			panic(fmt.Sprintf(errorMessage, key, strVal, "bool"))
		}
		value = boolVal
	}

	c.logValue("bool", key, strconv.FormatBool(value))
	return value
}

// loadMonitoring reads the Prometheus settings.
func (c parser) loadMonitoring(cfg *Config) {
	cfg.PrometheusURL = c.envStr(
		"PROMETHEUS_URL", "http://prometheus:9090",
	)
	cfg.ObservabilityIngestSecret = c.envSecret("OBSERVABILITY_INGEST_SECRET", "")
}

// loadWeb reads what the api needs to serve the web build.
func (c parser) loadWeb(cfg *Config) {
	cfg.WebDir = c.envStr("WEB_DIR", "")
	cfg.SentryDsnWeb = c.envSecret("SENTRY_DSN_WEB", "")
	cfg.PostHogKey = c.envSecret("POSTHOG_KEY", "")
	cfg.PostHogHost = c.envStr("POSTHOG_HOST", "")
	cfg.KoboGatewayRelease = c.envStr("KOBO_GATEWAY_RELEASE", "dev")
	cfg.OfflineDisabled = c.envStr("OFFLINE_DISABLED", "") == "1"
}

// dbMaxConnsDefault: workers runs two job-queue workers, web serves requests
// plus the light jobs (Steam sync fans out 10 at once).
func dbMaxConnsDefault(role string) int {
	if role == RoleWorkers {
		return 5
	}
	return 15
}

func (c parser) envRole() string {
	role := c.envStr("ROLE", RoleWeb)
	if role != RoleWeb && role != RoleWorkers {
		panic(fmt.Sprintf("invalid ROLE %q: want %q or %q", role, RoleWeb, RoleWorkers))
	}
	return role
}

// loadMovedApps reads where the apps with a database of their own keep their data.
func (c *parser) loadMovedApps(cfg *Config) {
	cfg.TodosDBDsn = c.envSecret("TODOS_DB_DSN", "")
	cfg.GamesDBDsn = c.envSecret("GAMES_DB_DSN", "")
	cfg.MoviesDBDsn = c.envSecret("MOVIES_DB_DSN", "")
	cfg.FamilyAddress = c.envStr("FAMILY_ADDRESS", "http://family:8002")
	cfg.TodosAddress = c.envStr("TODOS_ADDRESS", "http://todos:8002")
	cfg.BooksAddress = c.envStr("BOOKS_ADDRESS", "http://books:8002")
	cfg.FeedsAddress = c.envStr("FEEDS_ADDRESS", "http://feeds:8002")
	cfg.LearningPathsTodosKey = c.envSecret("LEARNINGPATHS_TODOS_KEY", "")
	cfg.LearningPathsBooksKey = c.envSecret("LEARNINGPATHS_BOOKS_KEY", "")
	cfg.LearningPathsFeedsKey = c.envSecret("LEARNINGPATHS_FEEDS_KEY", "")
	cfg.MoviesFamilyKey = c.envSecret("MOVIES_FAMILY_KEY", "")
	cfg.FoodDBDsn = c.envSecret("FOOD_DB_DSN", "")
	cfg.FoodFamilyKey = c.envSecret("FOOD_FAMILY_KEY", "")
	cfg.TasteFamilyKey = c.envSecret("TASTE_FAMILY_KEY", "")
	cfg.FeedsDBDsn = c.envSecret("FEEDS_DB_DSN", "")
	cfg.BooksDBDsn = c.envSecret("BOOKS_DB_DSN", "")
	cfg.ConnectionsAddress = c.envStr("CONNECTIONS_ADDRESS", "http://connections:8002")
	cfg.GamesConnectionsKey = c.envSecret("GAMES_CONNECTIONS_KEY", "")
	cfg.LearningPathsDBDsn = c.envSecret("LEARNINGPATHS_DB_DSN", "")
	cfg.TasteDBDsn = c.envSecret("TASTE_DB_DSN", "")
}

func New(logger *slog.Logger) Config {
	var cfg Config

	p := newParser(logger)

	cfg.Env = p.envStr("ENV", ProdEnv)
	cfg.Role = p.envRole()
	cfg.Port = p.envInt("PORT", 8000)
	cfg.Throttle = p.envBool("THROTTLE", true)
	cfg.WebURL = p.envStr("WEB_URL", "http://localhost:3000")
	cfg.APIURL = p.envStr("API_URL", "http://localhost:8000")
	cfg.SentryDsn = p.envSecret("SENTRY_DSN", "")
	cfg.SampleRate = p.envFloat("SAMPLE_RATE", 1.0)
	cfg.AccessExpiry = p.envStr("ACCESS_EXPIRY", "1h")
	cfg.RefreshExpiry = p.envStr("REFRESH_EXPIRY", "7d")
	cfg.AuthCacheTTL = p.envInt("AUTH_CACHE_TTL", 60)
	cfg.DBDsn = p.envSecret("DB_DSN", "postgres://postgres@localhost/postgres")
	p.loadMovedApps(&cfg)
	cfg.DBMaxConns = p.envInt("DB_MAX_CONNS", dbMaxConnsDefault(cfg.Role))
	// "dev" is the literal "no real deploy" sentinel web and kobo-gateway expect.
	cfg.Release = p.envStr("RELEASE", "dev")

	cfg.JWTSecret = p.envSecret("JWT_SECRET", "")
	cfg.OAuthHMACSecret = p.envSecret("OAUTH_HMAC_SECRET", "")
	cfg.OAuthOIDCPrivateKey = p.envSecret("OAUTH_OIDC_PRIVATE_KEY", "")
	cfg.OAuthRoutinesClientSecret = p.envSecret("OAUTH_ROUTINES_CLIENT_SECRET", "")
	cfg.AuthIssuer = p.envStr("AUTH_ISSUER", "")
	if cfg.AuthIssuer == "" {
		cfg.AuthIssuer = cfg.APIURL
	}
	p.loadPocketID(&cfg)

	cfg.SteamAPIKey = p.envSecret("STEAM_API_KEY", "")
	cfg.HardcoverAPIKey = p.envSecret("HARDCOVER_API_KEY", "")
	cfg.TMDBAPIKey = p.envSecret("TMDB_API_KEY", "")
	cfg.OpenRouterAPIKey = p.envSecret("TASTE_OPENROUTER_API_KEY", "")
	cfg.TasteGeneratorModel = p.envStr(
		"TASTE_GENERATOR_MODEL", "mistralai/mistral-medium-3-5",
	)

	cfg.R2AccountID = p.envStr("R2_ACCOUNT_ID", "")
	cfg.R2AccessKeyID = p.envSecret("R2_ACCESS_KEY_ID", "")
	cfg.R2SecretKey = p.envSecret("R2_SECRET_ACCESS_KEY", "")
	cfg.R2Bucket = p.envStr("R2_BUCKET", "")

	cfg.GithubOAuthClientID = p.envStr("GITHUB_OAUTH_CLIENT_ID", "")
	cfg.GithubOAuthClientSecret = p.envSecret("GITHUB_OAUTH_CLIENT_SECRET", "")
	p.factory(&cfg)
	cfg.SentryOAuthClientID = p.envStr("SENTRY_OAUTH_CLIENT_ID", "")
	cfg.SentryOAuthClientSecret = p.envSecret("SENTRY_OAUTH_CLIENT_SECRET", "")
	cfg.TodoistOAuthClientID = p.envStr("TODOIST_OAUTH_CLIENT_ID", "")
	cfg.TodoistOAuthClientSecret = p.envSecret("TODOIST_OAUTH_CLIENT_SECRET", "")
	cfg.EncryptionKey = p.envSecret("ENCRYPTION_KEY", "")

	cfg.ResendAPIKey = p.envSecret("RESEND_API_KEY", "")
	cfg.EmailFrom = p.envStr("EMAIL_FROM", "")
	cfg.NotifyEmailTo = p.envStr("NOTIFY_EMAIL_TO", "")

	cfg.EmailInboundDomain = p.envStr("EMAIL_INBOUND_DOMAIN", "")
	cfg.EmailInboundSecret = p.envSecret("EMAIL_INBOUND_SECRET", "")

	p.loadMonitoring(&cfg)
	p.loadWeb(&cfg)

	return cfg
}

func (c *parser) loadPocketID(cfg *Config) {
	cfg.PocketIDIssuer = c.envStr("POCKET_ID_ISSUER", "")
	cfg.PocketIDClientID = c.envStr("POCKET_ID_CLIENT_ID", "tools")
	cfg.MCPGatewayKey = c.envSecret("MCP_GATEWAY_KEY", "")
}
