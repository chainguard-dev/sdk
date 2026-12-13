# SDK

This repository contains the public [gRPC](https://grpc.io/) protos supporting
our services, plus packages to ease integration with the Chainguard platform.

## Updating `*.proto` files

After updating a `*.proto` you'll need to update the corresponding generated go
code.

### Using Docker (recommended)

Run codegen in an ephemeral container with all dependencies pre-installed. The
script lives at the repository root and regenerates this SDK along with every
other module:

```shell
../../hack/update-codegen-docker.sh
```

This requires Docker but no local installation of `protoc` or its plugins.

### Running locally

```shell
./hack/update-codegen.sh
```

#### Prerequisites

Install `protoc` [v36.2](https://github.com/protocolbuffers/protobuf/releases/tag/v36.2): https://grpc.io/docs/protoc-installation/

We currently require `protoc` v36.2.

Install `protoc` codegen dependencies:

```shell
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.30.0
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@v2.30.0
```

## Argos Platform Services

The `proto/platform/argos/v1` package exposes two gRPC services over the
platform endpoint.

### ArgosDocuments

`ArgosDocuments` manages organization-scoped, client-side-encrypted documents.
Callers require one of `CAP_ARGOS_DOCUMENTS_CREATE`, `CAP_ARGOS_DOCUMENTS_LIST`,
or `CAP_ARGOS_DOCUMENTS_DELETE` depending on the operation. Documents are
encrypted client-side before upload; the server never holds plaintext.

### ArgosOSV

`ArgosOSV` provides OSV-format vulnerability query access to the Private OSV
shared corpus. A coalition member reads every approved record; a mitigation
partner reads only the records that match its approved mitigation capabilities
and, if it declared any, its package interests. The service exposes four RPCs:

| RPC | HTTP | Description |
|-----|------|-------------|
| `Query` | `POST /argos/v1/osv/query` | Query vulnerabilities affecting a package at a version |
| `QueryBatch` | `POST /argos/v1/osv/querybatch` | Batch form of Query |
| `GetVuln` | `GET /argos/v1/osv/vulns/{id}` | Fetch a single OSV record by ID |
| `Dump` | `GET /argos/v1/osv/dump` | Stream a tar.gz archive of the records the caller reads: built on request for mitigation partners, and for coalition members by a streaming server, otherwise nightly |

Records are returned in [OSV schema](https://ossf.github.io/osv-schema/) format.

## Sandbox Platform Services

The `proto/chainguard/platform/sandbox/v1alpha1/` packages are the API of
Chainguard's sandbox platform: develop sessions (`chainctl develop`) and
Checks runs. They are alpha and may change incompatibly.

| Package | Contents |
|---------|----------|
| `session` | The `Sessions` service: develop sessions, their attach and exec streams, questions, and linked-account flows |
| `workflowrun` | The `Workflows` and `WorkflowRuns` services: workflow documents, runs, job logs, events, and exec trees |
| `workflow` | The CI configuration format (`Workflow`, `Job`, `Step`) |
| `verdict` | The result contract a finished run reports |
| `environment` | The content-addressed environment a guest boots |
| `digest` | The content address the other packages reference blobs by |
| `question` | Questions a session asks its owner, and their answers |

Each service is also reachable over HTTP/JSON at the paths its
`google.api.http` annotations name.

## Breaking Changes

While we make every effort to maintain backward compatibility and avoid breaking changes, we cannot guarantee that future updates to this SDK will be entirely non-breaking. As our platform evolves and new features are added, some modifications to the API surface may be necessary. We recommend pinning to specific versions in production environments and thoroughly testing updates before deployment.
