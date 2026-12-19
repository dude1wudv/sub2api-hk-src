package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const baseURL = "https://patrickapi.microedulab.com"

func credentials(platform, secret string) (map[string]any, error) {
	result := map[string]any{"base_url": baseURL, "api_key": secret}
	switch platform {
	case service.PlatformOpenAI, service.PlatformGemini, service.PlatformAnthropic, service.PlatformGrok, service.PlatformTypeSafe:
	case service.PlatformDeepseek:
		result["api_protocol"] = service.APIProtocolAdaptive
		result["api_base_urls"] = map[string]any{
			service.APIProtocolChatCompletions: baseURL,
			service.APIProtocolAnthropic:       baseURL,
			service.APIProtocolResponses:       baseURL,
		}
	default:
		return nil, errors.New("unverified provider")
	}
	return result, nil
}

// Use the atomic account + binding + scheduler outbox writer. No paid import probes.
func attach(ctx context.Context, client *ent.Client, drv *entsql.Driver, req job) (int64, error) {
	db := drv.DB()
	var platform string
	err := db.QueryRowContext(ctx, `select g.platform from branch_supply s join groups g on s.target_id=g.id
 where s.source_id=$1 and g.id=$2 and g.status='active' and g.deleted_at is null and not g.is_exclusive`, req.GroupID, req.TargetID).Scan(&platform)
	if err != nil {
		return 0, err
	}
	creds, err := credentials(platform, req.Secret)
	if err != nil {
		return 0, err
	}
	accounts := repository.NewAccountRepository(client, db, nil)
	name := fmt.Sprintf("Supply #%d", req.GroupID)
	var id int64
	err = db.QueryRowContext(ctx, "select id from accounts where name=$1 and deleted_at is null", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		writer, ok := accounts.(service.AccountDuplicateRepository)
		if !ok {
			return 0, errors.New("account writer unavailable")
		}
		account := &service.Account{Name: name, Platform: platform, Type: service.AccountTypeAPIKey, Credentials: creds,
			Priority: 1, Concurrency: req.Concurrency, Status: service.StatusActive, Schedulable: true, RateMultiplier: &req.Cost, AutoPauseOnExpired: true,
			Extra: map[string]any{"upstream_billing_probe_enabled": false, "upstream_billing_group_sync_enabled": false}}
		if err = writer.CreateWithAccountGroups(ctx, account, []service.AccountGroup{{GroupID: req.TargetID, Priority: 1}}); err != nil {
			return 0, err
		}
		id = account.ID
	} else if err != nil {
		return 0, err
	}
	saved, err := accounts.GetByID(ctx, id)
	if err != nil || saved.Platform != platform || saved.Type != service.AccountTypeAPIKey || !saved.Schedulable || saved.Status != service.StatusActive ||
		saved.GetCredential("api_key") != req.Secret || saved.GetCredential("base_url") != baseURL || len(saved.GroupIDs) != 1 || saved.GroupIDs[0] != req.TargetID {
		return 0, errors.New("account verification failed")
	}
	return id, nil
}
