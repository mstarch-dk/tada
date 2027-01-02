package mcpgateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// defaultArguments is how many bytes the arguments of one call may have, unless
// whoever runs tada sets another number.
const defaultArguments = 256 << 10

// ParseMaxArguments reads that setting. Empty: the default. The highest value is
// what one message of agentgateway may have.
func ParseMaxArguments(setting string) (int, error) {
	if setting == "" {
		return defaultArguments, nil
	}
	n, err := strconv.Atoi(setting)
	if err != nil || n < 1 || n > maxAnswer {
		return 0, fmt.Errorf("%q is not a number of bytes from 1 to %d", setting, maxAnswer)
	}
	return n, nil
}

// scope is what a call may be about.
type scope struct {
	Run, RepositoryID uuid.UUID
	Repositories      []string // its name in staging, and the one on the product host if it means no other; as owner/name
}

// checkArguments refuses a call that names another repository or another run. A
// tool gets both from headers of tada (hook.go) and needs no argument for them;
// this stops an agent that was talked into asking for something else.
func checkArguments(data json.RawMessage, s scope, most int) error {
	if len(data) > most {
		return fmt.Errorf("the arguments have %d bytes, and %d are allowed", len(data), most)
	}
	var arguments map[string]any
	if err := decode(data, &arguments); err != nil {
		return errors.New("the arguments are not a JSON object")
	}
	if hasNUL(arguments) {
		return errors.New("the arguments have a NUL character")
	}
	return s.check(arguments)
}

func (s scope) check(v any) error {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			if err := s.check(e); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, e := range v {
			if allowed := s.allowed(key); allowed != nil {
				if err := only(key, e, allowed); err != nil {
					return err
				}
			}
			if err := s.check(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// allowed returns the values that an argument with this name can have. Without a
// limit: nil.
func (s scope) allowed(key string) []string {
	owners, names := make([]string, len(s.Repositories)), make([]string, len(s.Repositories))
	for i, r := range s.Repositories {
		owners[i], names[i], _ = strings.Cut(r, "/")
	}
	switch strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "", " ", "").Replace(key)) {
	case "repository", "repo", "repositoryname", "reponame", "repositoryid", "repoid":
		return append(append(names, s.Repositories...), s.RepositoryID.String())
	case "owner", "org", "organization":
		return owners
	case "run", "runid":
		return []string{s.Run.String()}
	}
	return nil
}

// only refuses every value but the allowed ones, also in a list.
func only(key string, v any, allowed []string) error {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		for _, e := range v {
			if err := only(key, e, allowed); err != nil {
				return err
			}
		}
		return nil
	case string:
		for _, a := range allowed {
			if strings.EqualFold(v, a) {
				return nil
			}
		}
	}
	return fmt.Errorf("the argument %.100q names something else than the repository and the run of this agent", key)
}
