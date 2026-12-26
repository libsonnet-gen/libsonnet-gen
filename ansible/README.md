# Package publishing

`publish.yml` creates one public `<package>-libsonnet` repository per library in `libs/`, generates its contents, and pushes changes to `main`. Repository creation and publishing are idempotent.

## GitHub setup

Create a GitHub App in the `libsonnet-gen` organization with **Administration** and **Contents** set to read and write. Install it on all organization repositories, then configure these values in `libsonnet-gen/libsonnet-gen`:

- Actions variable `PUBLISH_APP_CLIENT_ID`: the app's client ID.
- Actions secret `PUBLISH_APP_KEY`: the app's private key.

The publish workflow runs when library files change on `main`. To run it manually, use **Run workflow** and enter package names separated by spaces, or `all`. Start with `cert-manager` before publishing all packages.

The workflow downloads the generator release named by `GENERATOR_VERSION` in `.github/workflows/publish.yml`; it does not build from the moving `main` branch. At most eight batches run concurrently, with four packages per batch.

## Local checks

Build the generator, then run the playbook against a local bare repository by skipping the `repo` tag and overriding `remote` and `checkout`:

```sh
make build
git init --bare build/cert-manager-libsonnet.git
git -C build/cert-manager-libsonnet.git symbolic-ref HEAD refs/heads/main
ansible-playbook -i ansible/inventory.py ansible/publish.yml \
  --limit cert-manager --skip-tags repo \
  -e "remote=$PWD/build/cert-manager-libsonnet.git" \
  -e "checkout=$PWD/build/cert-manager-checkout"
```

Run the same command twice. The second run should report no changes. Delete the bare repository and checkout before repeating the test from scratch.
