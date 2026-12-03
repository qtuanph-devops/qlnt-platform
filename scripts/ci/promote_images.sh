set -euo pipefail

promote_image() {
  local image="$1"
  local source_tag="$2"
  local target_tag="$3"
  local source_ref="ghcr.io/qtuanph-devops/${image}:${source_tag}"
  local target_ref="ghcr.io/qtuanph-devops/${image}:${target_tag}"
  local source_digest
  local target_digest

  source_digest="$(docker buildx imagetools inspect "$source_ref" | awk '$1 == "Digest:" { print $2; exit }')"
  if [[ -z "$source_digest" ]]; then
    echo "::error::Could not resolve source digest for $source_ref."
    return 1
  fi

  if target_digest="$(docker buildx imagetools inspect "$target_ref" 2>/dev/null | awk '$1 == "Digest:" { print $2; exit }')" &&
    [[ -n "$target_digest" ]]; then
    if [[ "$target_digest" != "$source_digest" ]]; then
      echo "::error::Refusing to overwrite $target_ref with a different digest."
      return 1
    fi
  else
    docker buildx imagetools create --tag "$target_ref" "$source_ref"
  fi

  target_digest="$(docker buildx imagetools inspect "$target_ref" | awk '$1 == "Digest:" { print $2; exit }')"
  if [[ "$source_digest" != "$target_digest" ]]; then
    echo "::error::Digest changed while promoting $image: $source_digest -> $target_digest."
    return 1
  fi
  echo "$image promoted as $target_tag at $target_digest"
}

if [[ "$PROMOTE_CORE" == "true" ]]; then
  promote_image qlnt-core "$CORE_SOURCE" "$CORE_TARGET"
fi
if [[ "$PROMOTE_WEB" == "true" ]]; then
  promote_image qlnt-web "$WEB_SOURCE" "$WEB_TARGET"
fi
