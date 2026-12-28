#!/bin/sh
set -eu

if [ -f /run/secrets/neon_api_key ]; then
  export NEON_API_KEY="$(tr -d '\r\n' < /run/secrets/neon_api_key)"
fi

if [ -z "${NEON_API_KEY:-}" ]; then
  echo "Neon storage build smoke test skipped: add a Render Secret File named neon_api_key to run the live test."
  exit 0
fi

export CI=true
export NPM_CONFIG_UPDATE_NOTIFIER=false

if npm install -g neon@latest; then
  NEON_CMD="neon"
else
  NEON_CMD="npx -y neon@latest"
fi

$NEON_CMD init -y --project-id rapid-dew-38021877 --branch main --services postgres,object-storage
$NEON_CMD config add bucket uploads
$NEON_CMD deploy
$NEON_CMD env pull

npm install --no-save files-sdk @aws-sdk/client-s3 @aws-sdk/s3-presigned-post @aws-sdk/s3-request-presigner
node --env-file=.env.local ./scripts/neon-storage-smoke.mjs

rm -f .env.local .env
echo "Neon Object Storage build smoke test passed."
