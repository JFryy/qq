# qq

[![Go](https://github.com/JFryy/qq/actions/workflows/go.yml/badge.svg)](https://github.com/JFryy/qq/actions/workflows/go.yml)
[![Docker Build](https://github.com/JFryy/qq/actions/workflows/docker-image.yml/badge.svg)](https://github.com/JFryy/qq/actions/workflows/docker-image.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/JFryy/qq)](https://golang.org/)
[![License](https://img.shields.io/github/license/JFryy/qq)](https://github.com/JFryy/qq/blob/main/LICENSE)
[![Latest Release](https://img.shields.io/github/v/release/JFryy/qq)](https://github.com/JFryy/qq/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/jfryy/qq)](https://hub.docker.com/r/jfryy/qq)

`qq` is a multi-format transcoder and query tool powered by `jq` syntax. It lets you query and convert between configuration and data formats without needing separate tools for each one.

![Using qq's interactive editor to find deployments short on replicas and export the results as CSV](docs/demo.webp)

Supported formats (read/write): `.json`, `.yaml`/`.yml`, `.toml`, `.xml`, `.hcl`/`.tf`, `.csv`, `.tsv`, `.ini`, `.properties`, `.gron`, `.jsonl`/`.ndjson`/`.jsonlines`, `.jsonc`, `.parquet`, `.msgpack`/`.mpk`, `.cbor`, `.avro`, `.base64`/`.b64`, `.env`

Read-only (output falls back to another encoder): `.html` (written as XML), `.txt`/`.text`/line and `.proto` (written as JSON)

## Transcoding Between Formats

Any input format can be transcoded to any output format in a single command. The input format is detected from the file extension, or set with `-i`/`--input` (required for stdin unless it is JSON). The output format is set with `-o`/`--output` and defaults to JSON; results are always written to stdout.

Queries that return `null` print it in the output format. Formats with no null (TOML, env, properties) print an empty document, and formats that only hold tables or records (CSV, TSV, INI, Parquet, Avro) report an error, as they do for any scalar result.

```sh
# YAML → JSON
qq '.' config.yaml -o json

# TOML → YAML
qq '.' pyproject.toml -o yaml

# CSV → Parquet
qq '.' data.csv -o parquet

# Avro → JSON (schema embedded in OCF file)
qq '.' events.avro

# JSON → CBOR
qq '.' payload.json -o cbor

# XML → TOML
qq '.root' config.xml -o toml

# Terraform HCL → JSON (useful for scripting)
qq '.' infra.tf -o json

# Pipe formats freely
cat file.msgpack | qq -i msgpack -o yaml
```

## Usage

Here's some example usage. `qq` is designed for usage in shell scripts.

```sh
# JSON is default in and output.
cat file.${ext} | qq -i ${ext}

# Extension is parsed, no need for input flag
qq '.' file.xml

# random example: query xml, grep with gron using qq io and output as json
qq file.xml -o gron | grep -vE "sweet.potatoes" | qq -i gron

# get some content from a site with html input
curl motherfuckingwebsite.com | bin/qq -i html '.html.body.ul.li[0]'

# interactive query builder mode on target file
qq . file.json --interactive

# streaming mode - parses JSON, JSONL, YAML, line/txt, CSV and TSV incrementally;
# other formats are read fully, then emitted as path/value pairs
qq --stream 'select(length == 2)' large.json

# slurp mode - read multiple inputs into an array
echo -e '{"id":1}\n{"id":2}' | qq -s 'map(.id)'

# preserve input key order (objects the query creates or modifies have sorted keys)
qq -k '.spec' deployment.yaml -o json

# exit-status - use in conditionals
echo '{"active":true}' | qq -e '.active' && echo "is active"

# several files run one after another, each in its own format;
# with -s they are combined into one array, e.g. to merge configs
qq -s '.[0] * .[1]' base.yaml prod.toml -o yaml
qq '{file: input_filename, name}' a.json b.yaml

# edit files in place, each written back in its own format (json, jsonl, yaml,
# toml, env, properties, gron). The query must produce one result per file, and
# files are left unchanged if the result would not read back the same. Comments
# and formatting are not preserved; add -k to keep key order in json and yaml.
qq -w '.spec.replicas = 3' deploy.yaml
qq --in-place '.version = "1.2.0"' package.json config.toml

# variables, environment and null input (no stdin or file is read)
qq --arg env prod --argjson replicas 3 '.deploy[$env].replicas = $replicas' config.yaml
qq -n -o yaml '{user: env.USER, home: $ENV.HOME}'

# read the expression from a file; all positional arguments are then input files
qq -f transform.jq input.yaml

# indentation (JSON and YAML; 0 gives compact JSON) and single-line JSON
qq --indent 4 . file.json
qq -c '.items[]' file.json

# several YAML results are written as separate documents
qq '.[]' list.yaml -o yaml

# shell completion (bash, zsh, fish, powershell)
source <(qq --completion bash)
qq --completion zsh > "${fpath[1]}/_qq"

# disable automatic string coercion in flat formats (csv, tsv, xml, ini, gron, line)
qq --no-auto-convert -i csv '.' data.csv
```

## Interactive mode

Run `qq -I deployment.yaml` to edit a jq query with the source and live results side by side. While a query is incomplete, the editor keeps the last successful preview visible.

- Press `Tab` to complete field names or jq functions, `Enter` to accept a suggestion, and `F1` for function help.
- Use `Ctrl+W` to switch which pane scrolls with `PgUp` and `PgDn`, or scroll either pane with the mouse.
- Press `Ctrl+O` to change the output format for both the preview and the final result.
- With menus closed, press `Esc` or `Ctrl+C` to run the query and write the result to stdout.

## Git

You can also use it for cleaner diffing of configuration files by adding to your `git/config` file a snippet such as

```
  [diff "csv"]
  textconv = "f(){ in=\"$1\"; \
      if command -v qq   >/dev/null 2>&1; then qq --monochrome-output --output gron --input csv  \"$in\" 2>/dev/null | sort && exit 0; fi; \
      cat \"$in\"; \
    }; f"
  [diff "env"]
    textconv = "f(){ qq --monochrome-output --output gron --input env  \"$1\" 2>/dev/null | sort || cat \"$1\"; }; f"
  [diff "html"]
    textconv = "f(){ qq --monochrome-output --output gron --input html \"$1\" 2>/dev/null | sort || cat \"$1\"; }; f"
  [diff "ini"]
    textconv = "f(){ qq --monochrome-output --output gron --input ini  \"$1\" 2>/dev/null | sort || cat \"$1\"; }; f"
  [diff "toml"]
    textconv = "f(){ qq --monochrome-output --output gron --input toml \"$1\" 2>/dev/null | sort || cat \"$1\"; }; f"
```

and to `git/attributes` correspondingly

```
*.csv diff=csv
*.env diff=env
*.html diff=html
*.ini diff=ini
*.toml diff=toml
```


## Installation

From brew:

```shell
brew install jfryy/tap/qq
```

From [AUR](https://aur.archlinux.org/packages/qq-git) (ArchLinux):

```shell
yay qq-git
```

From source (requires Go 1.26 or later)
```shell
make install
```

Download at releases [here](https://github.com/JFryy/qq/releases).

Docker quickstart:

```shell
# install the image
docker pull jfryy/qq

# run an example
echo '{"foo":"bar"}' | docker run -i jfryy/qq '.foo = "bazz"' -o tf
```

## Background

`qq` is inspired by `fq` and `jq`. `jq` is a powerful and succinct query tool, sometimes I would find myself needing to use another bespoke tool for another format than json, whether its something dedicated with json query built in or a simple converter from one configuration format to json to pipe into jq. `qq` aims to be a handly utility on the terminal or in shell scripts that can be used for most interaction with structured formats in the terminal. It can transcode configuration formats interchangeably between one-another with the power of `jq` and it has an `an interactive repl (with automcomplete)` to boot so you can have an interactive experience when building queries optionally. Many thanks to the authors of the libraries used in this project, especially `jq`, `gojq`, `gron` and `fq` for direct usage and/or inspiration for the project.

## Features

* Support a wide range of configuration formats and transform them interchangeably between each other.
* Quick and comprehensive querying of configuration formats without needing a pipeline of dedicated tools.
* Provide an interactive mode for building queries with autocomplete and realtime rendering preview.
* Streaming mode (`--stream`) (identical to jq's `--stream`) emits path-value pairs. JSON, JSONL, YAML, line/txt, CSV and TSV are parsed incrementally for memory-efficient processing of large files; other formats are read fully and then converted to path-value pairs.
* `qq` is broad, but performant encodings are still a priority, execution is quite fast despite covering a broad range of codecs. `qq` performs comparitively with dedicated tools for a given format.

## Contributions

All contributions are welcome to `qq`, especially for upkeep/optimization/addition of new encodings. See [CONTRIBUTING.md](CONTRIBUTING.md) for setup and how to add a codec.

## Thanks and Acknowledgements / Related Projects

This tool would not be possible without the following projects, this project is arguably more of a composition of these projects than a truly original work, with glue code, some dedicated encoders/decoders, and the interactive mode being original work.
Nevertheless, I hope this project can be useful to others, and I hope to contribute back to the community with this project.

* [gojq](https://github.com/itchyny/gojq): `gojq` is a pure Go implementation of jq. It is used to power the query engine of qq.
* [jq-lsp](https://github.com/wader/jq-lsp) provides jq function completion and inline documentation in the interactive editor.
* [fq](https://github.com/wader/fq) : fq is a `jq` like tool for querying a wide array of binary formats.
* [jq](https://github.com/jqlang/jq): `jq` is a lightweight and flexible command-line JSON processor.
* [gron](https://github.com/tomnomnom/gron): gron transforms JSON into discrete assignments that are easy to grep.
* [yq](https://github.com/mikefarah/yq): yq is a lightweight and flexible command-line YAML (and much more) processor.
* [goccy](https://github.com/goccy/go-json): goccy has quite a few encoders and decoders for various formats, and is used in the project for some encodings.
* [go-toml](https://github.com/BurntSushi/toml): go-toml is a TOML parser for Golang with reflection.
