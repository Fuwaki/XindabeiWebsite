#!/bin/bash
set -euo pipefail
umask 077
archive=${1:?缺少发布包}
keys=$(mktemp -d)
trap 'rm -f "$keys"/{ssh,sign,hosts,signature,binary}; rmdir "$keys"' EXIT
printf '%s\n' "${DEPLOY_SSH_KEY:?}" > "$keys/ssh"
printf '%s\n' "${RELEASE_SIGNING_KEY:?}" > "$keys/sign"
printf '%s\n' "${DEPLOY_KNOWN_HOSTS:?}" > "$keys/hosts"
unset DEPLOY_SSH_KEY RELEASE_SIGNING_KEY DEPLOY_KNOWN_HOSTS

# The forced command selects the environment, not the SSH client.
version=$(tar -xOzf "$archive" VERSION)
case $GITHUB_REF_NAME in
    main) payload=$archive ;;
    dev)
        # The dev key cannot install units, unpack files or run code as root.
        payload=$keys/binary
        tar -xOzf "$archive" smartcar-linux-x64 > "$payload" ;;
    *) exit 1 ;;
esac
namespace="smartcar-$GITHUB_REF_NAME-$GITHUB_RUN_NUMBER-$version"
ssh-keygen -q -Y sign -f "$keys/sign" -n "$namespace" < "$payload" > "$keys/signature"
{
    printf '%s %s ' "$version" "$GITHUB_RUN_NUMBER"
    base64 -w0 "$keys/signature"
    printf '\n'
    cat "$payload"
} | ssh -T -F /dev/null -i "$keys/ssh" -p "${DEPLOY_PORT:-22}" \
    -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes \
    -o "UserKnownHostsFile=$keys/hosts" -o ConnectTimeout=15 \
    "${DEPLOY_USER:?}@${DEPLOY_HOST:?}" deploy
