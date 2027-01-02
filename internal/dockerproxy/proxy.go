// Package dockerproxy stands between orchestrator-worker and a Docker daemon.
// Whoever may create any container owns the machine, so the worker does not get
// the socket. The proxy passes on only what internal/sandbox/docker needs, and
// it reads the body of every request (threat T06).
//
// It is a second, independent check of what that package does. A new setting
// there fails here until it is allowed on purpose.
package dockerproxy

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"tada/internal/environment"
	"tada/internal/sandbox/docker"
)

// Proxy is the http.Handler.
type Proxy struct {
	// Proof must fit before a sandbox is made. Nil on a machine that needs none.
	Proof *Proof
	// MemoryLog is the file in which the server records whose memory a container
	// used up (deploy/pilot/sandbox/memory-log.sh). Empty if it does not.
	MemoryLog string

	config  docker.Config
	targets []string // of the services
	client  *http.Client
	forward *httputil.ReverseProxy
}

// New returns a proxy to the daemon behind a Unix socket. The configuration is
// that of the worker, but each has its own copy.
func New(config docker.Config, socket string) (*Proxy, error) {
	if err := config.Check(); err != nil {
		return nil, err
	}
	p := &Proxy{config: config}
	for _, service := range config.Services {
		p.targets = append(p.targets, fmt.Sprintf("%d=%s", service.Port, service.Target))
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	p.client = &http.Client{Transport: transport, Timeout: time.Minute}
	p.forward = &httputil.ReverseProxy{
		Transport: transport, FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host, r.Out.Host = "http", "docker", "docker"
		},
	}
	return p, nil
}

// refusal is an answer to the worker.
type refusal struct {
	status int
	reason string
}

func (r refusal) Error() string { return "docker-proxy: " + r.reason }

func refuse(format string, args ...any) error {
	return refusal{http.StatusForbidden, fmt.Sprintf(format, args...)}
}

// onward is the request that goes to the daemon. Only what is here and the
// headers are sent.
type onward struct {
	path  string // without the version
	query url.Values
	body  any
}

var route = regexp.MustCompile(`^(/v1\.[0-9]{1,3})?/(_ping|version|info|containers|networks|exec|images)(?:/((?:sha256:)?[a-zA-Z0-9][a-zA-Z0-9_.-]*))?(?:/([a-z]+))?$`)

// serviceImage is the question whether the image of a service is there, by the
// checksum that an environment names. Such a name has slashes, so it has a route of
// its own. It fetches nothing.
var serviceImage = regexp.MustCompile(`^(/v1\.[0-9]{1,3})?(/images/[a-z0-9]+(?:[._:/-]+[a-z0-9]+)*@sha256:[0-9a-f]{64}/json)$`)

// maxBody of a request, except for the input of a command.
const maxBody = 1 << 20

// ServeHTTP implements http.Handler.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if image := serviceImage.FindStringSubmatch(r.URL.EscapedPath()); image != nil && r.Method == http.MethodGet && !strings.Contains(image[2], "..") {
		p.pass(w, r, image[1], onward{path: image[2]})
		return
	}
	parts := route.FindStringSubmatch(r.URL.EscapedPath())
	out, err := onward{}, refuse("%s %s is not allowed", r.Method, r.URL.Path)
	if parts != nil {
		var body []byte
		// The input of a command follows after the body, on the same connection.
		if body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody)); err == nil {
			out, err = p.check(r.Context(), r.Method, parts[2], parts[3], parts[4], r.URL.Query(), body)
		}
	}
	if err != nil {
		status := http.StatusBadGateway
		if refused := (refusal{}); errors.As(err, &refused) {
			status = refused.status
		}
		// Not the body, which has the variables of the sandbox.
		slog.Warn("refused", "method", r.Method, "path", r.URL.Path, "reason", err.Error())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": err.Error()})
		return
	}
	p.pass(w, r, parts[1], out)
}

// pass sends a request on, in the version of the API that the worker asked for.
func (p *Proxy) pass(w http.ResponseWriter, r *http.Request, version string, out onward) {
	r = r.Clone(r.Context())
	r.URL = &url.URL{Path: version + out.path, RawQuery: out.query.Encode()}
	r.Body, r.ContentLength, r.TransferEncoding = http.NoBody, 0, nil
	r.Header.Del("Content-Length")
	if out.body != nil {
		body, err := json.Marshal(out.body)
		if err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		r.Header.Set("Content-Type", "application/json")
	}
	p.forward.ServeHTTP(w, r)
}

// check allows a request, or fails.
func (p *Proxy) check(ctx context.Context, method, kind, name, action string, query url.Values, body []byte) (onward, error) {
	// Only these parameters of the query are passed on.
	with := func(path string, allowed ...string) onward {
		kept := url.Values{}
		for _, key := range allowed {
			if query.Has(key) {
				kept.Set(key, query.Get(key))
			}
		}
		return onward{path: path, query: kept}
	}
	switch what := strings.TrimSpace(method + " " + kind + " " + action); {
	case name == "" && action == "" && (what == "HEAD _ping" || what == "GET _ping" || what == "GET version" || what == "GET info"):
		return with("/" + kind), nil

	case what == "GET containers" && name == "json":
		filters, err := p.filters(query)
		return onward{path: "/containers/json", query: filters}, err
	case what == "GET networks" && name == "":
		filters, err := p.filters(query)
		if err == nil && strings.Contains(filters.Get("filters"), docker.AskProof) {
			err = p.proven()
		}
		if err == nil {
			err = p.usedUp(filters)
		}
		return onward{path: "/networks", query: filters}, err
	case what == "POST containers" && name == "create":
		out := with("/containers/create", "name")
		container, err := p.checkContainer(query.Get("name"), body)
		// The worker looks at the kernel when it starts, also before the proof.
		if err == nil && container.Labels[docker.LabelID] != "" {
			err = p.proven()
		}
		out.body = container
		return out, err
	case what == "POST networks" && name == "create":
		network, err := p.checkNetwork(body)
		if err == nil {
			err = p.proven()
		}
		return onward{path: "/networks/create", body: network}, err

	// The worker looks for the snapshot of a repository (internal/environment).
	case what == "GET images" && name == "json":
		filters, err := snapshotFilters(query)
		return onward{path: "/images/json", query: filters}, err
	case what == "GET images json" && imageID.MatchString(name):
		var image struct {
			Config struct{ Labels map[string]string }
		}
		if err := p.ask(ctx, "/images/"+name+"/json", &image); err != nil {
			return onward{}, err
		}
		if image.Config.Labels[environment.LabelSnapshot] == "" {
			return onward{}, refusal{http.StatusNotFound, "No such image: " + name}
		}
		return onward{path: "/images/" + name + "/json"}, nil

	case kind == "exec" && name != "":
		var exec struct{ ContainerID string }
		if err := p.ask(ctx, "/exec/"+name+"/json", &exec); err != nil {
			return onward{}, err
		}
		if _, err := p.own(ctx, "containers", exec.ContainerID); err != nil {
			return onward{}, err
		}
		switch what {
		case "GET exec json":
			return onward{path: "/exec/" + name + "/json"}, nil
		case "POST exec start":
			return onward{path: "/exec/" + name + "/start", body: map[string]bool{"Detach": false, "Tty": false}}, nil
		}
	case (kind == "containers" || kind == "networks") && name != "":
		// By its full id from here on, so that a name cannot change its meaning.
		id, err := p.own(ctx, kind, name)
		if err != nil {
			return onward{}, err
		}
		switch what {
		case "GET containers json", "POST containers start":
			return onward{path: "/containers/" + id + "/" + action}, nil
		case "POST containers wait":
			return with("/containers/"+id+"/wait", "condition"), nil
		case "POST containers attach":
			return with("/containers/"+id+"/attach", "stdout", "stderr", "stream"), nil
		case "POST containers exec":
			exec, err := checkExec(body)
			return onward{path: "/containers/" + id + "/exec", body: exec}, err
		case "DELETE containers":
			return with("/containers/"+id, "force", "v"), nil
		case "GET networks", "DELETE networks":
			return onward{path: "/networks/" + id}, nil
		}
	}
	return onward{}, refuse("%s %s %s is not allowed", method, kind, action)
}

// ask the daemon itself.
func (p *Proxy) ask(ctx context.Context, path string, answer any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil) //nolint:gosec // always the daemon, whatever the path
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req) //nolint:gosec // as above
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		// The docker command knows this text.
		return refusal{http.StatusNotFound, "No such object: " + path}
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("docker: GET %s: status %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(answer)
}

// own returns the id of a container or network of this namespace. Another one
// looks as if it did not exist.
func (p *Proxy) own(ctx context.Context, kind, name string) (string, error) {
	var object struct {
		ID     string `json:"Id"`
		Labels map[string]string
		Config struct{ Labels map[string]string }
	}
	path := "/" + kind + "/" + name
	if kind == "containers" {
		path += "/json"
	}
	if err := p.ask(ctx, path, &object); err != nil {
		return "", err
	}
	if cmp.Or(object.Labels[docker.LabelNamespace], object.Config.Labels[docker.LabelNamespace]) != p.config.Namespace {
		return "", refusal{http.StatusNotFound, "No such object: " + path}
	}
	return object.ID, nil
}

// usedUp answers the question whose memory a container used up, if the list is
// that question and the server knows. Otherwise the daemon gives an empty list.
func (p *Proxy) usedUp(query url.Values) error {
	var filters map[string]map[string]bool
	if err := json.Unmarshal([]byte(query.Get("filters")), &filters); err != nil {
		return err
	}
	for name := range filters["name"] {
		id, asked := strings.CutPrefix(name, docker.AskMemory)
		if !asked || p.MemoryLog == "" {
			continue
		}
		log, err := os.ReadFile(p.MemoryLog)
		if err != nil {
			slog.Error("whose memory a container used up", "error", err)
			return nil // the worker then says that nobody knows
		}
		for line := range strings.Lines(string(log)) {
			switch strings.TrimSpace(line) {
			case "own " + id:
				return refuse("%s", docker.OwnLimit)
			case "server " + id:
				return refuse("%s", docker.ServerFull)
			}
		}
	}
	return nil
}

var imageID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// snapshotFilters allows a list of the snapshots of one repository.
func snapshotFilters(query url.Values) (url.Values, error) {
	var filters map[string]map[string]bool
	if err := json.Unmarshal([]byte(query.Get("filters")), &filters); err != nil || len(filters) != 1 || len(filters["label"]) != 1 {
		return nil, refuse("a list of images needs a filter for the snapshots of a repository")
	}
	for label := range filters["label"] {
		if !strings.HasPrefix(label, environment.LabelLatest+"=") {
			return nil, refuse("a list of images needs a filter for the snapshots of a repository")
		}
	}
	data, err := json.Marshal(filters)
	return url.Values{"filters": {string(data)}}, err
}

// filters of a list, which must show only this namespace. They are written
// again, so that the daemon reads the same as this code.
func (p *Proxy) filters(query url.Values) (url.Values, error) {
	var filters map[string]map[string]bool
	if err := json.Unmarshal([]byte(query.Get("filters")), &filters); err != nil || !filters["label"][docker.LabelNamespace+"="+p.config.Namespace] {
		return nil, refuse("a list needs a filter for the namespace")
	}
	data, err := json.Marshal(filters)
	out := url.Values{"filters": {string(data)}}
	if query.Has("all") {
		out.Set("all", query.Get("all"))
	}
	return out, err
}
