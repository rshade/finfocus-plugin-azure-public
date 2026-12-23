#!/usr/bin/env bash
#
# Regenerates plan.json and state/*.tfstate in
# internal/pricing/testdata/terraform-real by running main.tf with the real
# azurerm provider against floci-az, a local Azure emulator. Plan and apply run
# on an internal Docker network with no route to Azure.
#
# floci-az has no virtual machine scale sets, so those state files are built
# from the plan by state.jq instead of an apply.
#
# Requirements: docker, jq.
#
# Usage: scripts/gen-terraform-fixtures.sh
#   FLOCI_IMAGE      emulator image (default floci/floci-az:0.20.0)
#   TERRAFORM_IMAGE  Terraform image (default hashicorp/terraform:1.16.1)

set -euo pipefail

FLOCI_IMAGE="${FLOCI_IMAGE:-floci/floci-az:0.20.0}"
TERRAFORM_IMAGE="${TERRAFORM_IMAGE:-hashicorp/terraform:1.16.1}"

for cmd in docker jq; do
    command -v "$cmd" >/dev/null 2>&1 || { echo "Error: $cmd is required" >&2; exit 1; }
done

ROOT="$(git rev-parse --show-toplevel)"
FIXTURE_DIR="$ROOT/internal/pricing/testdata/terraform-real"
NAME="terraform-fixtures-$$"
WORK_DIR="$(mktemp -d)"
OUT_DIR="$WORK_DIR/out"

cleanup() {
    docker rm -f "$NAME" >/dev/null 2>&1 || true
    docker network rm "$NAME" >/dev/null 2>&1 || true
    rm -rf "${WORK_DIR:?}"
}
trap cleanup EXIT

in_terraform() {
    local network="$1"
    shift
    docker run --rm --network "$network" --user "$(id -u):$(id -g)" \
        -e HOME=/work -e CHECKPOINT_DISABLE=1 -e TF_IN_AUTOMATION=1 -e TF_INPUT=0 \
        -v "$WORK_DIR:/work" -w /work --entrypoint sh "$TERRAFORM_IMAGE" -euc "$@"
}

cp "$FIXTURE_DIR/main.tf" "$WORK_DIR/"
if [ -f "$FIXTURE_DIR/.terraform.lock.hcl" ]; then
    cp "$FIXTURE_DIR/.terraform.lock.hcl" "$WORK_DIR/"
fi

docker network create --internal "$NAME" >/dev/null
docker run -d --name "$NAME" --network "$NAME" --network-alias floci-az \
    -e FLOCI_AZ_TLS_ENABLED=true -e FLOCI_AZ_HOSTNAME=floci-az \
    -e FLOCI_AZ_SERVICES_AKS_MOCKED=true "$FLOCI_IMAGE" >/dev/null

in_terraform bridge 'terraform init -no-color >/dev/null'

in_terraform "$NAME" '
for _ in $(seq 60); do
    wget -qO floci.crt http://floci-az:4577/_floci/tls-cert && break
    sleep 1
done
cat /etc/ssl/certs/ca-certificates.crt floci.crt > ca.pem
export SSL_CERT_FILE=/work/ca.pem
terraform plan -no-color -out=p.tfplan >/dev/null
terraform show -json p.tfplan > plan.json
grep -o "^resource \"[a-z_]*\" \"[a-z_]*\"" main.tf | grep -v scale_set \
    | sed "s/resource \"\(.*\)\" \"\(.*\)\"/-target=\1.\2/" > targets
terraform apply -no-color -auto-approve $(cat targets)
'

# Build every file here first, so a failure leaves the committed set untouched.
mkdir -p "$OUT_DIR/state"
jq . "$WORK_DIR/plan.json" > "$OUT_DIR/plan.json"
cp "$WORK_DIR/.terraform.lock.hcl" "$OUT_DIR/"

for file in "$FIXTURE_DIR"/state/*.tfstate; do
    type="$(basename "$file" .tfstate)"
    out="$OUT_DIR/state/$type.tfstate"
    case "$type" in
    *_scale_set)
        jq --arg type "$type" -f "$FIXTURE_DIR/state.jq" "$OUT_DIR/plan.json" > "$out"
        ;;
    *)
        # The emulator's keys and connection strings are fake, but secret
        # scanners cannot tell.
        jq --arg type "$type" '
            .resources |= map(select(.type == $type) | .instances |= map(del(.private)))
            | walk(if type == "object" then with_entries(
                if (.value | type) == "string" and .value != "" and .key != "public_key"
                    and (.key | test("password|secret|_key$|connection_string|certificate|kube_config"))
                then .value = "redacted" else . end) else . end)
            | if .resources == [] then error("no applied \($type)") else . end
        ' "$WORK_DIR/terraform.tfstate" > "$out"
        ;;
    esac
done

cp -R "$OUT_DIR/." "$FIXTURE_DIR/"
echo "Wrote ${FIXTURE_DIR#"$ROOT"/}"
