import os
import re
import subprocess
from pathlib import Path


def resolve_commit(platform_dir, revision):
    return subprocess.check_output(
        ["git", "-C", str(platform_dir), "rev-parse", f"{revision}^{{commit}}"],
        text=True,
    ).strip()


def is_ancestor(platform_dir, ancestor, descendant):
    return subprocess.run(
        ["git", "-C", str(platform_dir), "merge-base", "--is-ancestor", ancestor, descendant],
        check=False,
    ).returncode == 0


def main():
    source_sha = os.environ["SOURCE_SHA"]
    platform_dir = Path(os.environ["PLATFORM_DIR"]).resolve()
    deployment_dir = Path(os.environ["DEPLOYMENT_DIR"]).resolve()
    changed = {
        "core": os.environ["CHANGED_CORE"] == "true",
        "web": os.environ["CHANGED_WEB"] == "true",
    }
    source_commit = resolve_commit(platform_dir, source_sha)

    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        for service, should_promote in changed.items():
            if not should_promote:
                output.write(f"promote_{service}=false\n")
                continue

            revision = source_sha[:12]
            staging_tag = f"staging-{revision}"
            production_path = deployment_dir / "helm-charts" / service / "values.yaml"
            if not production_path.exists():
                raise SystemExit(f"Missing production chart values: {production_path}")
            matches = re.findall(
                r'(?m)^  tag:\s*["\']?production-([0-9a-f]{7,40})["\']?\s*$',
                production_path.read_text(),
            )
            if len(matches) != 1:
                raise SystemExit(f"Expected one production image tag in {production_path}")

            current_tag = f"production-{matches[0]}"
            current_commit = resolve_commit(
                platform_dir, current_tag.removeprefix("production-")
            )
            if source_commit == current_commit or is_ancestor(
                platform_dir, source_commit, current_commit
            ):
                print(f"Skipping stale production promotion for {service}: {current_tag} is newer.")
                output.write(f"promote_{service}=false\n")
                continue

            if not is_ancestor(platform_dir, current_commit, source_commit):
                parents = subprocess.check_output(
                    [
                        "git", "-C", str(platform_dir), "rev-list", "--parents",
                        "-n", "1", current_commit,
                    ],
                    text=True,
                ).split()
                staging_parent = parents[2] if len(parents) > 2 else ""
                if not staging_parent or not is_ancestor(
                    platform_dir, staging_parent, source_commit
                ):
                    raise SystemExit(
                        f"Cannot establish production ancestry for {service}; refusing to promote."
                    )

            output.write(f"promote_{service}=true\n")
            output.write(f"{service}_source={staging_tag}\n")
            output.write(f"{service}_target=production-{revision}\n")


if __name__ == "__main__":
    main()
