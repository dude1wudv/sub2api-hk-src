package schema

import (
	"github.com/Wei-Shaw/sub2api/ent/schema/mixins"
	"github.com/Wei-Shaw/sub2api/internal/domain"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// APIKey holds the schema definition for the APIKey entity.
type APIKey struct {
	ent.Schema
}

func (APIKey) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "api_keys"},
	}
}

func (APIKey) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixins.TimeMixin{},
		mixins.SoftDeleteMixin{},
	}
}

func (APIKey) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("user_id"),
		field.Int64("team_id").Optional().Nillable(),
		field.String("key").
			MaxLen(128).
			Optional().
			Unique().
			Comment("Legacy plaintext credential; NULL for hash-only rows"),
		field.String("key_hash").
			MaxLen(64).
			Optional().
			Unique().
			Comment("Lowercase hex SHA-256 of the API key; the only stored credential for regular user keys"),
		field.String("key_prefix").
			MaxLen(16).
			Optional().
			Comment("Display prefix (first 8 characters) of the API key"),
		field.String("key_cipher").
			Optional().
			Nillable().
			SchemaType(map[string]string{dialect.Postgres: "text"}).
			Comment("HK dual-track compatibility: enc:v2: ciphertext for internally managed keys (chat/charity) only"),
		field.String("name").
			MaxLen(100).
			NotEmpty(),
		field.Int64("group_id").
			Optional().
			Nillable(),
		field.JSON("routing_group_ids", []int64{}).Optional().Comment("Ordered smart routing groups; empty means fixed group"),
		field.String("anthropic_cache_ttl_mode").Default("inherit").MaxLen(10),
		field.Int("concurrency_limit").NonNegative().Default(0).Comment("API key concurrency limit (0 = no additional limit)"),
		field.String("status").
			MaxLen(20).
			Default(domain.StatusActive),
		field.Time("last_used_at").
			Optional().
			Nillable().
			Comment("Last usage time of this API key"),
		field.JSON("ip_whitelist", []string{}).
			Optional().
			Comment("Allowed IPs/CIDRs, e.g. [\"192.168.1.100\", \"10.0.0.0/8\"]"),
		field.JSON("ip_blacklist", []string{}).
			Optional().
			Comment("Blocked IPs/CIDRs"),

		// ========== Quota fields ==========
		// Quota limit in USD (0 = unlimited)
		field.Float("quota").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Quota limit in USD for this API key (0 = unlimited)"),
		// Used quota amount
		field.Float("quota_used").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Used quota amount in USD"),
		// Expiration time (nil = never expires)
		field.Time("expires_at").
			Optional().
			Nillable().
			Comment("Expiration time for this API key (null = never expires)"),

		// ========== Rate limit fields ==========
		// Rate limit configuration (0 = unlimited)
		field.Float("rate_limit_5h").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Rate limit in USD per 5 hours (0 = unlimited)"),
		field.Float("rate_limit_1d").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Rate limit in USD per day (0 = unlimited)"),
		field.Float("rate_limit_7d").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Rate limit in USD per 7 days (0 = unlimited)"),
		// Rate limit usage tracking
		field.Float("usage_5h").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Used amount in USD for the current 5h window"),
		field.Float("usage_1d").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Used amount in USD for the current 1d window"),
		field.Float("usage_7d").
			SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).
			Default(0).
			Comment("Used amount in USD for the current 7d window"),
		// Window start times
		field.Time("window_5h_start").
			Optional().
			Nillable().
			Comment("Start time of the current 5h rate limit window"),
		field.Time("window_1d_start").
			Optional().
			Nillable().
			Comment("Start time of the current 1d rate limit window"),
		field.Time("window_7d_start").
			Optional().
			Nillable().
			Comment("Start time of the current 7d rate limit window"),

		// ========== Downstream portal fields ==========
		field.Bool("downstream_enabled").
			Default(false).
			Comment("Whether dedicated downstream portal is enabled for this API key"),
		field.String("downstream_slug").
			MaxLen(64).
			Optional().
			Nillable().
			Comment("Unique random URL slug for downstream portal (/d/:slug)"),
		field.String("downstream_title").
			MaxLen(100).
			Default("").
			Comment("White-label title shown on downstream portal"),
		field.String("downstream_username").
			MaxLen(64).
			Default("").
			Comment("Username for downstream portal login"),
		field.String("downstream_password_hash").
			MaxLen(255).
			Default("").
			Sensitive().
			Comment("Bcrypt password hash for downstream portal login"),
		field.Int("downstream_credential_version").
			Default(1).
			Comment("Incremented to revoke existing downstream portal JWT sessions"),
		field.Float("downstream_rate_multiplier").
			SchemaType(map[string]string{dialect.Postgres: "decimal(10,4)"}).
			Default(1).
			Comment("Downstream billing rate multiplier relative to official total_cost"),
		field.Time("downstream_since").
			Optional().
			Nillable().
			Comment("Statistics start cutoff time for downstream portal"),
	}
}

func (APIKey) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("api_keys").
			Field("user_id").
			Unique().
			Required(),
		edge.From("group", Group.Type).
			Ref("api_keys").
			Field("group_id").
			Unique(),
		edge.To("usage_logs", UsageLog.Type),
		edge.To("workbench_credentials", WorkbenchCredential.Type),
		edge.To("workbench_launch_grants", WorkbenchLaunchGrant.Type),
		edge.To("chat_credentials", ChatCredential.Type),
	}
}

func (APIKey) Indexes() []ent.Index {
	return []ent.Index{
		// key 字段已在 Fields() 中声明 Unique()，无需重复索引
		index.Fields("user_id"),
		index.Fields("group_id"),
		index.Fields("status"),
		index.Fields("deleted_at"),
		index.Fields("last_used_at"),
		// Index for quota queries
		index.Fields("quota", "quota_used"),
		index.Fields("expires_at"),
	}
}
