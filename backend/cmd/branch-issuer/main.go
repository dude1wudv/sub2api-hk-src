// Command branch-issuer is an offline deployment tool, never a server route.
// The caller journals a fresh random secret on the host before sending it on stdin.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/atrest"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type job struct {
	Email       string
	UserID      int64
	GroupID     int64
	Secret      string
	Action      string
	TargetID    int64
	Concurrency int
	Cost        float64
}

func main() {
	var request job
	if json.NewDecoder(io.LimitReader(os.Stdin, 4096)).Decode(&request) != nil ||
		request.UserID < 1 || request.GroupID < 1 || request.Email == "" ||
		!regexp.MustCompile("^sk-[a-f0-9]{64}$").MatchString(request.Secret) ||
		(request.Action != "issue" && request.Action != "pause" && request.Action != "attach") ||
		(request.Action == "attach") != config.BranchSiteEnabled() {
		os.Exit(2)
	}
	id, err := run(request)
	if err != nil {
		// Neither server errors nor connection strings should reach deployment logs.
		fmt.Fprintln(os.Stderr, "Supply key operation rejected")
		os.Exit(1)
	}
	fmt.Println(id)
}

func run(req job) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := config.LoadForBootstrap()
	if err != nil {
		return 0, err
	}
	// Do not run application bootstrap, migrations or background jobs on the supplier.
	drv, err := entsql.Open(dialect.Postgres, cfg.Database.DSN())
	if err != nil {
		return 0, err
	}
	client := ent.NewClient(ent.Driver(drv))
	defer func() { _ = client.Close() }()
	db := drv.DB()
	if req.Action == "attach" {
		if _, err := atrest.ConfigureFromEnv(); err != nil || !atrest.Enabled() {
			return 0, errors.New("sealed storage required")
		}
		return attach(ctx, client, drv, req)
	}
	rdb := repository.InitRedis(cfg)
	defer func() { _ = rdb.Close() }()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return 0, err
	}
	users := repository.NewUserRepository(client, db)
	groups := repository.NewGroupRepository(client, db)
	repo := repository.NewAPIKeyRepository(client, db)
	keys := service.NewAPIKeyService(repo, users, groups, repository.NewUserSubscriptionRepository(client), nil, repository.NewAPIKeyCache(rdb), cfg)
	denied := errors.New("invalid supply binding")
	user, err := users.GetByEmail(ctx, req.Email)
	if err != nil || user.ID != req.UserID || !user.IsActive() {
		return 0, denied
	}
	name := fmt.Sprintf("branch-supply-%d", req.GroupID)
	current, err := repo.GetByKey(ctx, req.Secret)
	if err != nil && !errors.Is(err, service.ErrAPIKeyNotFound) {
		return 0, err
	}
	if current != nil && (current.UserID != user.ID || current.GroupID == nil || *current.GroupID != req.GroupID ||
		current.Name != name || current.TeamID != nil || len(current.RoutingGroupIDs) != 0) {
		return 0, denied
	}
	if req.Action == "pause" {
		if current == nil {
			return 0, nil
		}
		if current.Status == service.StatusActive {
			status := service.StatusDisabled
			if _, err = keys.Update(ctx, current.ID, user.ID, service.UpdateAPIKeyRequest{Status: &status}); err != nil {
				return 0, err
			}
		}
		return current.ID, nil
	}
	group, err := groups.GetByID(ctx, req.GroupID)
	if err != nil || group.IsExclusive || group.Status != service.StatusActive || group.IsSubscriptionType() || !user.CanBindGroup(group.ID, false) {
		return 0, denied
	}
	if current == nil {
		var conflict bool
		err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM api_keys WHERE user_id=$1 AND name=$2 AND deleted_at IS NULL)", user.ID, name).Scan(&conflict)
		if err != nil || conflict {
			return 0, denied
		}
		current, err = keys.Create(ctx, user.ID, service.CreateAPIKeyRequest{Name: name, GroupID: &req.GroupID, CustomKey: &req.Secret})
		if err != nil {
			return 0, err
		}
	}
	if current.Status != service.StatusActive {
		return 0, denied
	}
	checked, err := keys.GetByKey(ctx, req.Secret)
	if err != nil || checked.ID != current.ID || checked.UserID != user.ID || checked.GroupID == nil || *checked.GroupID != group.ID || checked.Status != service.StatusActive {
		return 0, denied
	}
	return checked.ID, nil
}
