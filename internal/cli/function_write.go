package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.anx.io/go-anxcloud/pkg/api"

	e5e "go.anx.io/go-anxcloud/pkg/apis/e5e/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

type functionFields struct {
	name, app, runtime, entrypoint      string
	archive                             string
	git, s3                             e5e.StorageBackendMeta
	env, secrets, hosts                 []string
	memory, cpu, concurrency, keepAlive int
	timeout                             time.Duration
}

func newFunctionWriteCommand(opts *globalOptions, create bool) *cobra.Command {
	r := functionResource(opts)
	fields := functionFields{git: e5e.StorageBackendMeta{StorageBackendMetaGit: &e5e.StorageBackendMetaGit{}}, s3: e5e.StorageBackendMeta{StorageBackendMetaS3: &e5e.StorageBackendMetaS3{}}}
	save := func(ctx context.Context, cmd *cobra.Command, input string) (e5e.Function, error) {
		return fields.save(ctx, cmd, r, input, create)
	}
	var cmd *cobra.Command
	if create {
		cmd = command.Create(opts, r.noun, r.columns, func(ctx context.Context, cmd *cobra.Command) (e5e.Function, error) { return save(ctx, cmd, "") })
	} else {
		cmd = command.Update(opts, r.noun, r.columns, save)
	}
	if create {
		cmd.Example = "  anexia function create --name health --app storefront --runtime python --entrypoint main --archive source.zip"
	} else {
		cmd.Example = "  anexia function update health --archive source.zip"
	}
	fields.register(cmd)
	registerCompletion(cmd, "app", appResource(opts).completion())
	if !create {
		cmd.ValidArgsFunction = firstCompletion(r.completion())
	}
	if create {
		command.Required(cmd, "name", "app", "runtime", "entrypoint")
	} else {
		for _, name := range []string{"git-username-file", "git-password-file", "git-private-key-file", "s3-access-key-file", "s3-secret-key-file"} {
			cmd.Flags().Lookup(name).Usage += " (pass an empty flag value to clear)"
		}
	}
	return cmd
}

func (f *functionFields) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.name, "name", "", "function name")
	flags.StringVar(&f.app, "app", "", "application name or identifier")
	flags.StringVar(&f.runtime, "runtime", "", "function runtime")
	flags.StringVar(&f.entrypoint, "entrypoint", "", "function entrypoint")
	flags.StringVar(&f.archive, "archive", "", "local archive (replaces the whole source)")
	flags.StringVar(&f.git.URL, "git-url", "", "Git repository URL without credentials (Git flags replace the whole source)")
	flags.StringVar(&f.git.Branch, "git-branch", "", "Git branch")
	flags.StringVar(&f.git.Username, "git-username-file", "", "Git username from a file or - for stdin")
	flags.StringVar(&f.git.Password, "git-password-file", "", "Git password from a file or - for stdin")
	flags.StringVar(&f.git.PrivateKey, "git-private-key-file", "", "Git private key from a file or - for stdin")
	flags.StringVar(&f.s3.Endpoint, "s3-endpoint", "", "S3 endpoint without credentials (S3 flags replace the whole source)")
	flags.StringVar(&f.s3.BucketName, "s3-bucket", "", "S3 bucket name")
	flags.StringVar(&f.s3.ObjectPath, "s3-object", "", "S3 object path")
	flags.StringVar(&f.s3.AccessKey, "s3-access-key-file", "", "S3 access key from a file or - for stdin")
	flags.StringVar(&f.s3.SecretKey, "s3-secret-key-file", "", "S3 secret key from a file or - for stdin")
	flags.StringArrayVar(&f.env, "env", nil, "environment variable KEY=VALUE (repeatable)")
	flags.StringArrayVar(&f.secrets, "secret-env", nil, "secret environment variable KEY=FILE (repeatable; - for stdin)")
	flags.StringArrayVar(&f.hosts, "hostname", nil, "hostname mapping host=ip (repeatable)")
	flags.IntVar(&f.memory, "memory", 0, "memory quota in MiB")
	flags.IntVar(&f.cpu, "cpu", 0, "CPU time quota in percent")
	flags.DurationVar(&f.timeout, "execution-timeout", 0, "timeout for one function run (positive whole seconds, e.g. 30s)")
	flags.IntVar(&f.concurrency, "concurrency", 0, "concurrency quota")
	flags.IntVar(&f.keepAlive, "keep-alive", 0, "keep-alive quota (API does not document the unit)")
}

func (f *functionFields) save(ctx context.Context, cmd *cobra.Command, r e5eResource[e5e.Function, *e5e.Function], input string, create bool) (e5e.Function, error) {
	var item e5e.Function
	if !create {
		changed := false
		cmd.LocalNonPersistentFlags().VisitAll(func(flag *pflag.Flag) {
			changed = changed || (flag.Changed && flag.Name != "help")
		})
		if !changed {
			return item, errmap.Usagef("nothing to update")
		}
		current, err := r.get(ctx, cmd, input)
		if err != nil {
			return item, err
		}
		item = current
	}
	usedStdin := false
	read := func(path string) (string, error) {
		if path == "-" && usedStdin {
			return "", errmap.Usage(errFunctionStdinReuse)
		}
		usedStdin = usedStdin || path == "-"
		b, err := command.ReadInput(cmd.InOrStdin(), path)
		return string(b), err
	}
	if err := f.apply(ctx, cmd, r.opts, &item, read, create); err != nil {
		return e5e.Function{}, err
	}
	a, err := r.opts.API(cmd.Flags())
	if err != nil {
		return e5e.Function{}, err
	}
	if create {
		err = a.Create(ctx, &item)
	} else {
		err = a.Update(ctx, &functionCredentialUpdate{Function: &item, clear: f.clearedCredentials(cmd)})
	}
	if err != nil {
		return e5e.Function{}, safeFunctionError(err)
	}
	redactFunction(&item)
	return item, nil
}

func (f *functionFields) apply(ctx context.Context, cmd *cobra.Command, opts *globalOptions, item *e5e.Function, read func(string) (string, error), create bool) error {
	flags := cmd.Flags()
	for _, field := range []struct {
		flag, value string
		dest        *string
	}{
		{"name", f.name, &item.Name}, {"runtime", f.runtime, &item.Runtime}, {"entrypoint", f.entrypoint, &item.Entrypoint},
	} {
		if !flags.Changed(field.flag) {
			continue
		}
		if strings.TrimSpace(field.value) == "" {
			return errmap.Usagef("--%s must not be empty", field.flag)
		}
		*field.dest = field.value
	}
	for _, field := range []struct {
		flag  string
		value int
		dest  *int
	}{
		{"memory", f.memory, &item.QuotaMemory}, {"cpu", f.cpu, &item.QuotaCPU}, {"concurrency", f.concurrency, &item.QuotaConcurrency}, {"keep-alive", f.keepAlive, &item.KeepAlive},
	} {
		if !flags.Changed(field.flag) {
			continue
		}
		if field.value <= 0 {
			return errmap.Usagef("--%s must be positive; the Engine client cannot send zero", field.flag)
		}
		*field.dest = field.value
	}
	if flags.Changed("execution-timeout") {
		if f.timeout <= 0 || f.timeout%time.Second != 0 {
			return errmap.Usagef("--execution-timeout must be a positive whole number of seconds")
		}
		item.QuotaTimeout = int(f.timeout / time.Second)
	}
	if flags.Changed("app") {
		id, err := appResource(opts).resolve(ctx, cmd, f.app)
		if err != nil {
			return err
		}
		item.ApplicationIdentifier = id
	}
	item.State, item.DeploymentState = "", ""
	if err := f.source(cmd, item, read, create); err != nil {
		return err
	}
	return f.configuration(item, read)
}

func (f *functionFields) source(cmd *cobra.Command, item *e5e.Function, read func(string) (string, error), create bool) error {
	flags := cmd.Flags()
	git, s3, archive := false, false, flags.Changed("archive")
	flags.VisitAll(func(flag *pflag.Flag) {
		if !flag.Changed {
			return
		}
		git = git || strings.HasPrefix(flag.Name, "git-")
		s3 = s3 || strings.HasPrefix(flag.Name, "s3-")
	})
	switch {
	case git && s3 || archive && (git || s3):
		return errmap.Usagef("choose exactly one source: Git, S3 or --archive")
	case git:
		meta := *f.git.StorageBackendMetaGit
		if item.StorageBackend == e5e.StorageBackendGit && item.StorageBackendMeta != nil && item.StorageBackendMeta.StorageBackendMetaGit != nil {
			old := item.StorageBackendMeta.StorageBackendMetaGit
			if !flags.Changed("git-branch") {
				meta.Branch = old.Branch
			}
			if err := requireSourceCredentials(cmd, map[string]string{"git-username-file": old.Username, "git-password-file": old.Password, "git-private-key-file": old.PrivateKey}); err != nil {
				return err
			}
		}
		if !sourceURL(meta.URL) {
			return errmap.Usagef("Git requires --git-url with a URL without embedded credentials or query parameters")
		}
		if flags.Changed("git-branch") && meta.Branch == "" {
			return errmap.Usagef("--git-branch must not be empty")
		}
		if err := readFunctionCredentials(cmd, read, create, map[string]*string{"git-username-file": &meta.Username, "git-password-file": &meta.Password, "git-private-key-file": &meta.PrivateKey}); err != nil {
			return err
		}
		item.StorageBackend = e5e.StorageBackendGit
		item.StorageBackendMeta = &e5e.StorageBackendMeta{StorageBackendMetaGit: &meta}
	case s3:
		meta := *f.s3.StorageBackendMetaS3
		if item.StorageBackend == e5e.StorageBackendS3 && item.StorageBackendMeta != nil && item.StorageBackendMeta.StorageBackendMetaS3 != nil {
			old := item.StorageBackendMeta.StorageBackendMetaS3
			if err := requireSourceCredentials(cmd, map[string]string{"s3-access-key-file": old.AccessKey, "s3-secret-key-file": old.SecretKey}); err != nil {
				return err
			}
		}
		if !sourceURL(meta.Endpoint) || meta.BucketName == "" || meta.ObjectPath == "" {
			return errmap.Usagef("S3 requires --s3-endpoint (without credentials), --s3-bucket and --s3-object")
		}
		if (meta.AccessKey == "") != (meta.SecretKey == "") {
			return errmap.Usagef("supply both S3 credential files or clear both")
		}
		if err := readFunctionCredentials(cmd, read, create, map[string]*string{"s3-access-key-file": &meta.AccessKey, "s3-secret-key-file": &meta.SecretKey}); err != nil {
			return err
		}
		item.StorageBackend = e5e.StorageBackendS3
		item.StorageBackendMeta = &e5e.StorageBackendMeta{StorageBackendMetaS3: &meta}
	case archive:
		if f.archive == "" || f.archive == "-" {
			return errmap.Usagef("--archive requires a local file")
		}
		data, err := read(f.archive)
		if err != nil {
			return err
		}
		contentType := mime.TypeByExtension(filepath.Ext(f.archive))
		if contentType == "" {
			contentType = http.DetectContentType([]byte(data))
		}
		item.StorageBackend = e5e.StorageBackendArchive
		item.StorageBackendMeta = &e5e.StorageBackendMeta{StorageBackendMetaArchive: &e5e.StorageBackendMetaArchive{Name: filepath.Base(f.archive), Content: "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString([]byte(data))}}
	case create:
		return errmap.Usagef("choose exactly one source: Git, S3 or --archive")
	case item.StorageBackend == e5e.StorageBackendArchive:
		if item.StorageBackendMeta == nil || item.StorageBackendMeta.StorageBackendMetaArchive == nil || strings.TrimSpace(item.StorageBackendMeta.Content) == "" {
			return errmap.Usagef("cannot preserve archive contents; supply --archive again")
		}
	case item.StorageBackend == e5e.StorageBackendGit || item.StorageBackend == e5e.StorageBackendS3:
		return errmap.Usagef("cannot preserve existing source credentials; provide the Git or S3 source again with its credentials")
	}
	return nil
}

func sourceURL(input string) bool {
	u, err := url.Parse(input)
	return err == nil && u.Scheme != "" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

var errFunctionStdinReuse = errors.New("only one input can read from stdin")

func functionInputError(err error, input string) error {
	if errors.Is(err, errFunctionStdinReuse) {
		return err
	}
	if pathErr, ok := errors.AsType[*os.PathError](err); ok {
		return errmap.Usagef("cannot read %s: %v", input, pathErr.Err)
	}
	return errmap.Usagef("cannot read %s", input)
}

type functionCredentialUpdate struct {
	*e5e.Function
	clear []string
}

func (f *functionFields) clearedCredentials(cmd *cobra.Command) []string {
	var fields []string
	for _, entry := range []struct{ flag, field, input string }{
		{"git-username-file", "git_username", f.git.Username},
		{"git-password-file", "git_password", f.git.Password},
		{"git-private-key-file", "git_private_key", f.git.PrivateKey},
		{"s3-access-key-file", "s3_access_key", f.s3.AccessKey},
		{"s3-secret-key-file", "s3_secret_key", f.s3.SecretKey},
	} {
		if entry.input == "" && cmd.Flags().Changed(entry.flag) {
			fields = append(fields, entry.field)
		}
	}
	return fields
}

func (f *functionCredentialUpdate) FilterAPIRequestBody(_ context.Context) (any, error) {
	if len(f.clear) == 0 {
		return f.Function, nil
	}
	data, err := json.Marshal(f.StorageBackendMeta)
	if err != nil {
		return nil, err
	}
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	for _, field := range f.clear {
		meta[field] = json.RawMessage(`""`)
	}
	return struct {
		*e5e.Function
		Meta map[string]json.RawMessage `json:"storage_backend_meta"`
	}{Function: f.Function, Meta: meta}, nil
}

func requireSourceCredentials(cmd *cobra.Command, existing map[string]string) error {
	for _, flag := range []string{"git-username-file", "git-password-file", "git-private-key-file", "s3-access-key-file", "s3-secret-key-file"} {
		if existing[flag] != "" && !cmd.Flags().Changed(flag) {
			return errmap.Usagef("source flags replace the whole source; supply the existing credential again with --%s or clear it with --%s=", flag, flag)
		}
	}
	return nil
}

func readFunctionCredentials(cmd *cobra.Command, read func(string) (string, error), create bool, fields map[string]*string) error {
	for flag, dest := range fields {
		if !cmd.Flags().Changed(flag) {
			continue
		}
		if *dest == "" {
			if create {
				return errmap.Usagef("--%s requires a file, or - for stdin", flag)
			}
			continue
		}
		value, err := read(*dest)
		if err != nil {
			return functionInputError(err, "credential input for --"+flag)
		}
		trimmed := strings.TrimRight(value, "\r\n")
		if trimmed == "" {
			return errmap.Usagef("--%s input must not be empty", flag)
		}
		if flag != "git-private-key-file" {
			value = trimmed
		}
		*dest = value
	}
	return nil
}

func (f *functionFields) configuration(item *e5e.Function, read func(string) (string, error)) error {
	vars := []e5e.EnvironmentVariable{}
	replaced := map[string]bool{}
	existingSecrets := map[string]bool{}
	if item.EnvironmentVariables != nil {
		for _, v := range *item.EnvironmentVariables {
			if v.Secret {
				existingSecrets[v.Name] = true
			}
		}
	}
	for _, group := range []struct {
		values []string
		secret bool
	}{{f.env, false}, {f.secrets, true}} {
		for _, pair := range group.values {
			key, value, ok := strings.Cut(pair, "=")
			if !ok || key == "" || replaced[key] {
				return errmap.Usagef("use one KEY=VALUE or KEY=FILE per environment variable")
			}
			if group.secret {
				if value == "" {
					return errmap.Usagef("--secret-env requires a file or - for variable %q", key)
				}
				result, err := read(value)
				if err != nil {
					return functionInputError(err, fmt.Sprintf("--secret-env input for variable %q", key))
				}
				value = strings.TrimRight(result, "\r\n")
				if value == "" {
					return errmap.Usagef("--secret-env input for variable %q must not be empty", key)
				}
			} else if existingSecrets[key] {
				return errmap.Usagef("%q is an existing secret; use --secret-env to update it", key)
			}
			replaced[key] = true
			vars = append(vars, e5e.EnvironmentVariable{Name: key, Value: value, Secret: group.secret})
		}
	}
	if item.EnvironmentVariables != nil {
		for _, v := range *item.EnvironmentVariables {
			if replaced[v.Name] {
				continue
			}
			if v.Secret {
				return errmap.Usagef("cannot preserve secret environment variable %q; supply it again with --secret-env", v.Name)
			}
			vars = append(vars, v)
		}
	}
	if len(vars) > 0 || item.EnvironmentVariables != nil {
		item.EnvironmentVariables = &vars
	}
	hosts := []e5e.Hostname{}
	replaced = map[string]bool{}
	for _, pair := range f.hosts {
		key, value, ok := strings.Cut(pair, "=")
		_, err := netip.ParseAddr(value)
		if !ok || key == "" || replaced[key] || err != nil {
			return errmap.Usagef("use one --hostname host=ip per hostname")
		}
		replaced[key] = true
		hosts = append(hosts, e5e.Hostname{Hostname: key, IP: value})
	}
	if item.Hostnames != nil {
		for _, h := range *item.Hostnames {
			if !replaced[h.Hostname] {
				hosts = append(hosts, h)
			}
		}
	}
	if len(hosts) > 0 || item.Hostnames != nil {
		item.Hostnames = &hosts
	}
	return nil
}

func safeFunctionError(err error) error {
	if err == nil || errors.Is(err, command.ErrPageBackstop) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if status, ok := errors.AsType[api.HTTPError](err); ok {
		code := status.StatusCode()
		return fmt.Errorf("HTTP %d: %w", code, api.NewHTTPError(code, "", nil, nil))
	}
	switch errmap.ExitCode(err) {
	case errmap.ExitAuth:
		return errmap.ErrAuth
	case errmap.ExitNotFound:
		return api.ErrNotFound
	case errmap.ExitTimeout:
		return context.DeadlineExceeded
	case errmap.ExitRateLimited:
		if rate, ok := errors.AsType[api.RateLimitError](err); ok {
			return rate
		}
		return api.RateLimitError{}
	default:
		if _, ok := errors.AsType[*url.Error](err); ok {
			return errors.New("connection to the Engine failed")
		}
		return errors.New("could not process the Engine response; details omitted to protect secrets")
	}
}
