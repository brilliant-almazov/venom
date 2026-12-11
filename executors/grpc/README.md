# Venom - Executor Grpc

Step to execute a gRPC request

Based on `grpcurl`, see [grpcurl](https://github.com/fullstorydev/grpcurl) for more information.
This executor relies on the gRPC server reflection, which should be enabled on the server as described 
[here](https://github.com/grpc/grpc/blob/master/doc/server-reflection.md). 
gRPC server reflection is not enabled by default and not implemented for every gRPC library,
make sure your library of choice supports reflection before implementing tests using this executor.
gRPC server reflection also does not properly work with `gogo/protobuf`: grpc/grpc-go#1873

## Tests

Results of tests are parsed as JSON and saved in `systemoutjson`. Status codes correspond 
to the official status codes of gRPC.
You can find what individual return codes mean [here](https://github.com/grpc/grpc/blob/master/doc/statuscodes.md).

## Input

In your yaml file, you can use:

```yaml
  - url mandatory
  - service mandatory: service to call
  - method mandatory: list, describe, or method of the endpoint
  - data optional: data to marshal to JSON and send as a request; a list sends a client stream, one message per item in order, then closes the stream and asserts the single response
  - headers optional: data to send as additional headers
  - connect_timeout optional: The maximum time, in seconds, to wait for connection to be established. Defaults to 10 seconds
  - timeout optional: deadline of the call itself, in seconds or as a Go duration (4s, 500ms); a passed deadline ends the call with result.code 4 (DEADLINE_EXCEEDED), not with a step error
  - cancel_after_send optional: a client stream is cancelled after its last message instead of being closed; the server sees the client cancel, result.code is 1 (CANCELLED)
  - default_fields optional: whether json formatter should emit default fields
  - include_text_separator optional: when protobuf string formatter is invoked to format multiple messages, all messages after the first one will be prefixed with character (0x1E)
  - tls_client_cert optional: a chain of certificates to identify the caller, first certificate in the chain is considered as the leaf, followed by intermediates. Setting it enables mutual TLS authentication. Set the PEM content or the path to the PEM file.
  - tls_client_key optional: private key corresponding to the certificate. Set the PEM content or the path to the PEM file.
  - tls_root_ca optional: defines additional root CAs to perform the call. Can contain multiple CAs concatenated together. Set the PEM content or the path to the PEM file.
  - ignore_verify_ssl optional: set to true if you use a self-signed SSL on remote for example
```

Example:

```yaml

name: Title of TestSuite
testcases:

- name: request GRPC
  steps:
  - type: grpc
    url: serverUrlWithoutHttp:8090
    data:
      foo: bar
    service: coolService.api
    method: GetAllFoos
    assertions:
    - result.code ShouldEqual 0
    - result.systemoutjson.foo ShouldEqual bar
```

Example client stream (a header message, then chunk messages):

```yaml

name: Title of TestSuite
vars:
  header:
    name: orders.xml
    content_type: application/xml
testcases:

- name: client stream
  steps:
  - type: grpc
    url: serverUrlWithoutHttp:8090
    method: files.v1.Transformer/TransformFile
    data:
      - header: {{.header}}
      - chunk: PG9yZGVy
      - chunk: IGlkPSI3Ij4=
    assertions:
    - result.code ShouldEqual 0
    - result.systemoutjson.status ShouldEqual DONE
```

Example TLS:

```yaml

name: Title of TestSuite
testcases:

- name: request GRPC
  steps:
  - type: grpc
    url: serverUrlWithoutHttp:8090
    tls_root_ca: |-
      -----BEGIN CERTIFICATE-----
      ...
      -----END CERTIFICATE-----
    ignore_verify_ssl: true # true for self signed certificates
    data:
      foo: bar
    service: coolService.api
    method: GetAllFoos
    assertions:
    - result.code ShouldEqual 0
    - result.systemoutjson.foo ShouldEqual bar
```

Example mutual TLS:

```yaml

name: Title of TestSuite
testcases:

- name: request GRPC
  steps:
  - type: grpc
    url: serverUrlWithoutHttp:8090
    tls_root_ca: |-
      -----BEGIN CERTIFICATE-----
      ...
      -----END CERTIFICATE-----
    tls_client_cert: |-
      -----BEGIN CERTIFICATE-----
      ...
      -----END CERTIFICATE-----
    tls_client_key: |-
      -----BEGIN PRIVATE KEY-----
      ...
      -----END PRIVATE KEY-----
    ignore_verify_ssl: true # true for self signed certificates
    data:
      foo: bar
    service: coolService.api
    method: GetAllFoos
    assertions:
    - result.code ShouldEqual 0
    - result.systemoutjson.foo ShouldEqual bar
```

Optional field of a request built from reflection: with `request_from_reflection: true`, a `fill` path whose value is
empty is skipped, so the field stays as built (an optional field is left out of the request). A user executor can
expose an optional field as an input with an empty default and send it only when a step gives a value:

```yaml
executor: create_item
input:
  name: item
  note: ""        # optional: sent only when the step sets it
steps:
- type: grpc
  url: "{{.grpc_url}}"
  service: items.v1.ItemService
  method: CreateItem
  request_from_reflection: true
  fill:
    name: "{{.input.name}}"
    note: "{{.input.note}}"
```

The protocol of such a step lists the message the call sent under `- sent request:`, one field per line.

## Output

```yaml
executor
systemout
systemerr
err
code
timeseconds
```

- result.timeseconds: execution duration
- result.executor.executor.script: script executed
- result.err: if exists, this field contains error; a request that does not marshal (a string in an int field, an unknown field) is reported here, with no result.code, instead of failing the step

```yaml
- type: grpc
  data: {shard: "abc"}
  assertions:
    - result.err ShouldNotBeEmpty
- type: grpc
  timeout: 4s
  assertions:
    - result.code ShouldEqual 4
- type: grpc
  data: [{header: {name: a.bin}}, {chunk: AAA}]
  cancel_after_send: true
  assertions:
    - result.code ShouldEqual 1
```
- result.systemout: Standard Output of executed script
- result.systemerr: Error Output of executed script
- result.code: Exit Code
