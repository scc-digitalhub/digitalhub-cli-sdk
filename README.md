# digitalhub-cli-sdk

A Go SDK for the **DigitalHub Core API**.

The SDK maps Core's services one to one. It knows no entity: an entity (artifact, run, project, or one added later) is a DTO the client composes from the SDK's models, served by SDK services built on the paths Core exposes for it. The knowledge of how entities are composed stays in Core and in the client (e.g. `dhcli`).

---

## 📦 Installation

```bash
go get github.com/scc-digitalhub/digitalhub-cli-sdk
```

---

## 🧱 Packages

| Package | Core counterpart | What it does |
| --- | --- | --- |
| `sdk/core` | HTTP API | Client, configuration, `*core.Error` (Core's `ErrorResponse`), `Page`/`Pageable`, path conventions |
| `sdk/models` | `commons/models` | DTO building blocks: `Base`, `Metadata`, `Spec`, `Status`, `Extensions`, the `With*` interfaces, metadata views, `State` |
| `sdk/services/entity` | `EntityService`, `VersionableEntityService` | Create, get, update (PUT), patch (merge), delete, search; versions by name |
| `sdk/services/lifecycle` | `LifecycleManager` | `Perform(id, action)`: `POST {base}/{id}/{action}` |
| `sdk/services/files` | — | S3 with credentials and HTTP(S) downloads: list, upload, download, with `FileInfo` as Core's |
| `sdk/services/logs` | `LogService` | The logs of an entity (runs): `GET {base}/{id}/logs`, content decoded |
| `sdk/services/resourcemetrics` | `ResourceMetricsService` | Resources used by the instance, a project or a run |
| `sdk/services/extensions` | `ExtensionManager` | The extensions of an entity: list, store, create; by id with `entity.Service` on `/-/{project}/extensions` |
| `sdk/services/secrets` | `SecretService` (data) | The values of a project's secrets, by name: `GET`/`PUT {base}/data`; the secret objects with `entity.Service` on `/-/{project}/secrets` |
| `sdk/services/schemas` | `SchemaService` | The JSON Schemas of an entity's kinds: list one page (optionally by parent, `of`), get by kind |

More services (relationships, …) will follow the same pattern.

---

## 🚀 Usage

### Compose a DTO

```go
type Artifact struct {
	models.Base                          // id, name, kind, project, key, user
	models.Metadata   `json:"metadata,omitempty"`
	models.Spec       `json:"spec,omitempty"`
	models.Status     `json:"status,omitempty"`
	models.Extensions `json:"extensions,omitempty"`
}
```

Like Core's DTO classes, a composed type keeps only the fields it declares: unknown top-level fields are dropped. Content inside `metadata`, `spec`, `status` and `extensions` is kept.

### Build services on Core's paths

```go
c, err := core.New(core.Config{
	Endpoint:    os.Getenv("DHCORE_ENDPOINT"),
	APIVersion:  "v1",
	AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
})

base := core.ContextPath("my-project", "artifacts") // /-/my-project/artifacts
artifacts := entity.NewVersionable[Artifact](c, base)
actions := lifecycle.New[Artifact](c, base)

latest, err := artifacts.GetLatestByName(ctx, "my-data")
page, err := artifacts.SearchLatest(ctx, url.Values{"kind": {"artifact"}}, core.Pageable{Size: 50})
```

Projects live outside any project context: `entity.New[Project](c, core.Path("projects"))`.

### Update and patch

`Update` sends the whole object (PUT). `Patch` is for state changes: Core validates the body as a whole DTO, so copy `Base`, and merges `metadata` and `status` as a JSON merge patch (arrays are replaced). `spec` is merged only with `force`.

```go
_, err = artifacts.Patch(ctx, a.ID, Artifact{
	Base:   a.Base,
	Status: models.Status{"state": models.StateReady, "files": files},
}, false)
```

### Lifecycle actions

```go
runs := lifecycle.New[Run](c, core.ContextPath("my-project", "runs"))
r, err := runs.Perform(ctx, runID, "stop")
```

### Files

```go
fs, err := files.New(ctx, files.Config{
	AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"),
	SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
	Region:    os.Getenv("AWS_REGION"),
	Endpoint:  os.Getenv("AWS_ENDPOINT_URL"), // S3-compatible stores, e.g. MinIO
})

infos, err := fs.Upload(ctx, "./data", "s3://datalake/my-project/artifact/my-data/", &files.Options{
	Progress: func(p files.Progress) { /* render */ },
})
paths, err := fs.Download(ctx, "s3://datalake/my-project/artifact/my-data/", "./out", nil)
```

Without `Options.Overwrite`, a transfer that would replace existing files fails with a `*files.ExistsError` before writing anything.

### Logs, metrics, extensions

```go
entries, err := logs.New(c, core.ContextPath("my-project", "runs")).List(ctx, runID)
fmt.Print(string(entries[0].Content)) // decoded from Core's base64

m, err := resourcemetrics.New(c, core.ContextPath("my-project", "runs")).Get(ctx, runID)
all, err := resourcemetrics.New(c, "").Get(ctx, "") // the whole instance

exts := extensions.New(c, core.ContextPath("my-project", "artifacts"))
ext, err := exts.Create(ctx, artifactID, extensions.Extension{Base: models.Base{Name: "notes", Kind: "note"}})
byID := entity.New[extensions.Extension](c, core.ContextPath("my-project", "extensions"))
```

### Secrets

A secret is an entity, its value is kept apart (by the provider, Kubernetes): create the object, then store the value. Core needs the secret to exist before storing; a read skips names without a secret.

```go
type Secret struct {
	models.Base
	models.Metadata `json:"metadata,omitempty"`
	models.Spec     `json:"spec,omitempty"`
	models.Status   `json:"status,omitempty"`
}

base := core.ContextPath("my-project", "secrets")
s, err := entity.New[Secret](c, base).Create(ctx, Secret{
	Base: models.Base{Name: "token", Kind: "secret", Project: "my-project"},
	Spec: models.Spec{"path": "secret://token", "provider": "kubernetes"},
})
err = secrets.New(c, base).Store(ctx, map[string]string{"token": "s3cr3t"})
values, err := secrets.New(c, base).Read(ctx, "token") // map[token:s3cr3t]
```

### Schemas

The schemas of the kinds Core knows, per entity (`function`, `run`, `metadata`, …). `Schema` is the kind's JSON Schema and `UISchema` the console's form layout, both as Core sends them. `List` returns one page: the caller walks the pages.

```go
svc := schemas.New(c, core.Path("schemas")) // or core.ContextPath("my-project", "schemas")

page, err := svc.List(ctx, "run", "FUNCTION:python", core.Pageable{}) // run kinds of python functions
for _, s := range page.Content {
	fmt.Println(s.Kind, s.Of) // python+job:run [TASK:python+job FUNCTION:python]
}
s, err := svc.Get(ctx, "function", "python")
```

### Errors

```go
if core.IsNotFound(err) { … }
var e *core.Error
if errors.As(err, &e) { fmt.Println(e.Status, e.Message, e.ErrorCode) }
```

---

## ⚠️ Deprecated v0.2 services

`sdk/config`, `sdk/services/crud`, `sdk/services/run` and `sdk/services/transfer` are deprecated and will be removed. The rest of this section documents them.

### 🔧 Configuration

The SDK uses the same configuration model as the DigitalHub CLI.
Configuration can be provided via environment variables (recommended for external programs).

```go
package main

import (
	"os"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:      os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:   os.Getenv("DHCORE_API_VERSION"),
			AccessToken:  os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
	}
	_ = cfg
}
```

#### Required environment variables

| Variable            | Example                       |
| ------------------- | ----------------------------- |
| DHCORE_ENDPOINT     | https://core.dev.atlas.fbk.eu |
| DHCORE_API_VERSION  | v1                            |
| DHCORE_ACCESS_TOKEN | eyJhbGciOi...                 |

#### Optional S3/MinIO variables (TransferService)

These are used when you call `transfer.Upload(...)` / `transfer.Download(...)`.

| Variable              | Example                            |
| --------------------- | ---------------------------------- |
| AWS_ACCESS_KEY_ID     | A68K...                            |
| AWS_SECRET_ACCESS_KEY | ...                                |
| AWS_SESSION_TOKEN     | ...                                |
| AWS_REGION            | us-east-1                          |
| AWS_ENDPOINT_URL      | https://minio-api.dev.atlas.fbk.eu |
| S3_BUCKET             | datalake                           |

> Note: The SDK config struct uses `config.S3Config{...}`; you can map env vars however you prefer in your app.

---

### 🚀 Usage Examples

> In the examples below, **`endpoint`** is the Core resource endpoint (e.g. `"artifacts"`, `"functions"`, `"runs"`).
> If you start from CLI-like resource names, you can reuse the same mapping used by the CLI:
>
> ```go
> endpoint := utils.TranslateEndpoint(resource) // e.g. "runs" -> "run"
> ```

---

#### CRUD: list resources (all pages)

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/crud"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:     os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:  os.Getenv("DHCORE_API_VERSION"),
			AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
	}

	ctx := context.Background()

	svc, err := crud.NewCrudService(ctx, cfg)
	if err != nil {
		panic(err)
	}

	items, _, err := svc.ListAllPages(ctx, crud.ListRequest{
		ResourceRequest: crud.ResourceRequest{
			Project:  "project-name",
			Resource: "artifacts",
		},
		Params: map[string]string{
			"size": "200",
			"sort": "updated,asc",
		},
	})
	if err != nil {
		panic(err)
	}

	out, _ := json.MarshalIndent(items, "", "  ")
	fmt.Println(string(out))
}
```

---

#### CRUD: get a resource

##### Get by ID

```go
body, _, err := svc.Get(ctx, crud.GetRequest{
	ResourceRequest: crud.ResourceRequest{
		Project:  "project-name",
		Resource: "artifacts",
	},
	ID: "artifact-id",
})
_ = body
_ = err
```

##### Get latest version by name (CLI-compatible semantics)

```go
body, _, err := svc.Get(ctx, crud.GetRequest{
	ResourceRequest: crud.ResourceRequest{
		Project:  "project-name",
		Resource: "artifacts",
	},
	// When ID is empty, Get uses:
	// ?name=<name>&versions=latest
	Name: "my-artifact",
})
_ = body
_ = err
```

---

#### CRUD: create a resource (from file or name)

```go
package main

import (
	"context"
	"os"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/crud"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:     os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:  os.Getenv("DHCORE_API_VERSION"),
			AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
	}

	ctx := context.Background()
	svc, err := crud.NewCrudService(ctx, cfg)
	if err != nil {
		panic(err)
	}

	err = svc.Create(ctx, crud.CreateRequest{
		ResourceRequest: crud.ResourceRequest{
			Project:  "project-name",
			Resource: "artifacts",
		},
		// One of:
		// - FilePath: "/path/to/resource.yaml"
		// - Name:     "my-resource"
		FilePath: "/path/to/artifact.yaml",
		ResetID:  false,
	})
	if err != nil {
		panic(err)
	}
}
```

---

#### CRUD: update a resource (raw JSON body)

```go
body := []byte(`{"project":"project-name","kind":"...","spec":{"foo":"bar"}}`)

err := svc.Update(ctx, crud.UpdateRequest{
	ResourceRequest: crud.ResourceRequest{
		Project:  "project-name",
		Resource: "artifacts",
	},
	ID:   "artifact-id",
	Body: body,
})
if err != nil {
	panic(err)
}
```

---

#### CRUD: delete a resource (by ID or by name)

```go
// Delete by ID
err := svc.Delete(ctx, crud.DeleteRequest{
	ResourceRequest: crud.ResourceRequest{
		Project:  "project-name",
		Resource: "artifacts",
	},
	ID:      "artifact-id",
	Cascade: false,
})
if err != nil {
	panic(err)
}

// Delete all versions by name
err = svc.Delete(ctx, crud.DeleteRequest{
	ResourceRequest: crud.ResourceRequest{
		Project:  "project-name",
		Resource: "artifacts",
	},
	Name:    "my-artifact",
	Cascade: false,
})
if err != nil {
	panic(err)
}
```

---

### ▶️ Run / Stop / Resume (RunService)

The `run` service replicates the CLI behavior:

- resolves functions by name or ID
- finds or creates tasks
- creates runs with the correct `kind` (e.g. `python+job` → `python+job:run`)

```go
package main

import (
	"context"
	"os"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/run"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:     os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:  os.Getenv("DHCORE_API_VERSION"),
			AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
	}

	ctx := context.Background()

	runSvc, err := run.NewRunService(ctx, cfg)
	if err != nil {
		panic(err)
	}

	// Create a run (kind is normalized to "<taskKind>:run")
	req := run.RunRequest{
		Project:      "project-name",
		TaskKind:     "python+job",   // normalized to "python+job:run"
		FunctionName: "test-run",     // or FunctionID
		// FunctionID: "....",
		InputSpec: map[string]any{
			"input": 123,
		},
	}
	if err := runSvc.Run(ctx, req); err != nil {
		panic(err)
	}

	// Stop / Resume a runnable resource (e.g. runs)
	_, _, _ = runSvc.Stop(ctx, run.StopRequest{
		RunResourceRequest: run.RunResourceRequest{
			Project:  "project-name",
			Resource: "runs",
			ID:       "run-id",
		},
	})

	_, _, _ = runSvc.Resume(ctx, run.ResumeRequest{
		RunResourceRequest: run.RunResourceRequest{
			Project:  "project-name",
			Resource: "runs",
			ID:       "run-id",
		},
	})
}
```

The SDK automatically generates the correct run kind:

```json
{
  "kind": "python+job:run"
}
```

---

### 📜 Logs (CLI-compatible semantics)

Logs are retrieved via the same `/logs` API used by the CLI, and the default container name is inferred from `spec.task` if you don’t provide one.

```go
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/run"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:     os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:  os.Getenv("DHCORE_API_VERSION"),
			AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
	}

	ctx := context.Background()
	svc, err := run.NewRunService(ctx, cfg)
	if err != nil {
		panic(err)
	}

	// 1) Get logs list
	logBody, _, err := svc.GetLogs(ctx, run.LogRequest{
		RunResourceRequest: run.RunResourceRequest{
			Project:  "project-name",
			Resource: "runs",
			ID:       "run-id",
		},
	})
	if err != nil {
		panic(err)
	}

	// 2) Parse logs and print the main container (same as CLI)
	var logs []interface{}
	if err := json.Unmarshal(logBody, &logs); err != nil {
		panic(err)
	}

	// Compute default container like the CLI:
	// - GET resource to read spec.task
	// - container name is: c-<taskFormatted>-<id>
	resBody, _, err := svc.GetResource(ctx, run.LogRequest{
		RunResourceRequest: run.RunResourceRequest{
			Project:  "project-name",
			Resource: "runs",
			ID:       "run-id",
		},
	})
	if err != nil {
		panic(err)
	}
	var m map[string]interface{}
	_ = json.Unmarshal(resBody, &m)

	spec := m["spec"].(map[string]interface{})
	task := spec["task"].(string)
	taskFormatted := strings.ReplaceAll(task[:strings.Index(task, ":")], "+", "")
	mainContainer := fmt.Sprintf("c-%s-%s", taskFormatted, "run-id")

	// Find matching entry and print base64 decoded content
	for _, e := range logs {
		em := e.(map[string]interface{})
		st := em["status"].(map[string]interface{})
		if st["container"] == mainContainer {
			contentB64 := em["content"].(string)
			raw, _ := base64.StdEncoding.DecodeString(contentB64)
			fmt.Println(string(raw))
			break
		}
	}
}
```

> Tip: if you already know the container name, you can directly filter the logs list by `status.container`.

---

### 📈 Metrics (CLI-compatible semantics)

Metrics are read from the selected container log entry (`status.metrics`) exactly like the CLI.

```go
package main

import (
	"context"
	"os"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/run"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:     os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:  os.Getenv("DHCORE_API_VERSION"),
			AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
	}

	ctx := context.Background()
	svc, err := run.NewRunService(ctx, cfg)
	if err != nil {
		panic(err)
	}

	// Prints pretty JSON or "No metrics for this run."
	if err := svc.PrintMetrics(ctx, run.MetricsRequest{
		RunResourceRequest: run.RunResourceRequest{
			Project:  "project-name",
			Resource: "runs",
			ID:       "run-id",
		},
		// Container: "" // optional; if empty, infer main container like CLI
	}); err != nil {
		panic(err)
	}
}
```

---

### ⬆️⬇️ Upload / Download (S3 / MinIO)

The transfer service uses:

- Core API to discover/download/upload resources
- S3-compatible object storage for the actual file transfer

```go
package main

import (
	"context"
	"os"

	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/config"
	"github.com/scc-digitalhub/digitalhub-cli-sdk/sdk/services/transfer"
)

func main() {
	cfg := config.Config{
		Core: config.CoreConfig{
			BaseURL:     os.Getenv("DHCORE_ENDPOINT"),
			APIVersion:  os.Getenv("DHCORE_API_VERSION"),
			AccessToken: os.Getenv("DHCORE_ACCESS_TOKEN"),
		},
		S3: config.S3Config{
			AccessKey:   os.Getenv("AWS_ACCESS_KEY_ID"),
			SecretKey:   os.Getenv("AWS_SECRET_ACCESS_KEY"),
			AccessToken: os.Getenv("AWS_SESSION_TOKEN"),
			Region:      os.Getenv("AWS_REGION"),
			EndpointURL: os.Getenv("AWS_ENDPOINT_URL"),
		},
	}

	ctx := context.Background()

	tr, err := transfer.NewTransferService(ctx, cfg)
	if err != nil {
		panic(err)
	}

	// Upload (bucket is optional; your CLI uses "datalake" as default)
	_, err = tr.Upload(ctx, "artifacts", transfer.UploadRequest{
		Project:  "project-name",
		Resource: "artifacts",
		Name:     "my-artifact",
		Input:    "/tmp/data.bin",
		Verbose:  true,
		Bucket:   os.Getenv("S3_BUCKET"),
	})
	if err != nil {
		panic(err)
	}

	// Download
	_, err = tr.Download(ctx, "artifacts", transfer.DownloadRequest{
		Project:     "project-name",
		Resource:    "artifacts",
		Name:        "my-artifact",
		Destination: "/tmp/out",
		Verbose:     true,
	})
	if err != nil {
		panic(err)
	}
}
```

---

## 🧪 Running tests

```bash
go test ./...
```

The `files` service has integration tests against an S3-compatible store, e.g. MinIO:

```bash
docker run -d -p 9000:9000 quay.io/minio/minio server /data
DH_TEST_S3_ENDPOINT=http://localhost:9000 DH_TEST_S3_ACCESS_KEY=minioadmin DH_TEST_S3_SECRET_KEY=minioadmin \
  go test -tags integration ./sdk/services/files/
```

Set `DH_TEST_S3_LARGE=1` to also test multipart uploads (a 105 MB sparse file).

The deprecated v0.2 services have integration tests against a running Core, enabled by `DHCORE_ENDPOINT`, `DHCORE_API_VERSION` and `DHCORE_ACCESS_TOKEN`.

---

## 📁 Repository layout

```
sdk/
  core/            HTTP client, errors, paging, paths
  models/          DTO building blocks
  services/
    entity/        EntityService, VersionableEntityService
    lifecycle/     LifecycleManager
    files/         S3 with credentials, HTTP(S) downloads
    logs/          logs of runs
    resourcemetrics/ resources used
    extensions/    extensions of entities
    secrets/       values of secrets
    crud/          deprecated
    run/           deprecated
    transfer/      deprecated
  config/          deprecated
```

The SDK is fully self-contained under `/sdk` and can be imported independently of the CLI.

---

## 🪪 License

Apache-2.0
