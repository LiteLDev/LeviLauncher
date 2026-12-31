package liphost

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	lipconfig "github.com/LiteLDev/lip/sdk/go/config"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/liteldev/LeviLauncher/internal/config"
)

// configProvider stores the settings of the lip SDK that LeviLauncher has in
// its config.json. LeviLauncher has no settings per instance, so a workspace
// has no values and cannot be given any.
type configProvider struct{}

// NewConfigProvider creates a host.ConfigProvider backed by config.json.
func NewConfigProvider() host.ConfigProvider { return configProvider{} }

func (p configProvider) Get(ctx context.Context, workspace *string, key string) (*string, error) {
	values, err := p.List(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if v, ok := values[key]; ok {
		return &v, nil
	}
	return nil, nil
}

func (configProvider) List(ctx context.Context, workspace *string) (map[string]string, error) {
	values := map[string]string{}
	if err := ctx.Err(); err != nil || workspace != nil {
		return values, err
	}
	c, err := config.Load()
	if err != nil {
		return nil, err
	}
	if proxy := strings.TrimSpace(c.GithubProxy); proxy != "" {
		values[lipconfig.GithubProxy] = proxy
	}
	if c.RunHooks != nil {
		values[lipconfig.RunHooks] = strconv.FormatBool(*c.RunHooks)
	}
	return values, nil
}

func (configProvider) Set(ctx context.Context, workspace *string, key, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if workspace != nil {
		return fmt.Errorf("LeviLauncher has no settings per instance")
	}
	switch key {
	case lipconfig.GithubProxy:
		// An empty github_proxy in config.json is one that is not set, which
		// follows the mirror switch instead of reaching GitHub directly.
		if value == "" {
			return fmt.Errorf("LeviLauncher cannot store an empty %s; turn off the mirror instead", key)
		}
		return config.Update(func(c *config.AppConfig) { c.GithubProxy = value })
	case lipconfig.RunHooks:
		on, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%s must be true or false", key)
		}
		return config.Update(func(c *config.AppConfig) { c.RunHooks = &on })
	}
	return fmt.Errorf("LeviLauncher does not store %s", key)
}

func (configProvider) Delete(ctx context.Context, workspace *string, key string) error {
	if err := ctx.Err(); err != nil || workspace != nil {
		return err
	}
	switch key {
	case lipconfig.GithubProxy:
		return config.Update(func(c *config.AppConfig) { c.GithubProxy = "" })
	case lipconfig.RunHooks:
		return config.Update(func(c *config.AppConfig) { c.RunHooks = nil })
	}
	return nil
}
