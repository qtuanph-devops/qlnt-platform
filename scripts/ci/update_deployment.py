import os
import re
import subprocess
from pathlib import Path


def run(command, cwd=None, check=True):
    return subprocess.run(command, cwd=cwd, check=check, text=True)


def resolve_commit(platform_dir, revision):
    return subprocess.check_output(
        ["git", "-C", str(platform_dir), "rev-parse", f"{revision}^{{commit}}"],
        text=True,
    ).strip()


def is_ancestor(platform_dir, ancestor, descendant):
    return run(
        ["git", "-C", str(platform_dir), "merge-base", "--is-ancestor", ancestor, descendant],
        check=False,
    ).returncode == 0


def image_path(deployment_dir, service):
    return deployment_dir / "helm-charts" / service / "values.yaml"


def replace_image_tag(path, tag):
    content = path.read_text()
    updated, count = re.subn(r"(?m)^  tag:.*$", f'  tag: "{tag}"', content)
    if count != 1:
        raise SystemExit(f"Expected one image.tag in {path}, found {count}")
    path.write_text(updated)


def update_staging_tag(path, platform_dir, incoming_sha, tag):
    content = path.read_text()
    match = re.search(
        r'(?m)^  tag:\s*["\']?((?:staging|production|sha)-[0-9a-f]{7,40})["\']?\s*$',
        content,
    )
    if match is None:
        raise SystemExit(f"Could not read the current image tag in {path}")

    current_sha = resolve_commit(platform_dir, match.group(1).rsplit("-", 1)[1])
    incoming_commit = resolve_commit(platform_dir, incoming_sha)
    if current_sha == incoming_commit:
        print(f"{path} already points to {tag}.")
        return False
    if is_ancestor(platform_dir, incoming_commit, current_sha):
        print(f"Skipping stale image update for {path}: {match.group(1)} is newer than {tag}.")
        return False
    if not is_ancestor(platform_dir, current_sha, incoming_commit):
        raise SystemExit(f"Image history for {path} is not linear; refusing an unsafe update.")
    replace_image_tag(path, tag)
    return True


def main():
    mode = os.environ["DEPLOY_ENV"]
    platform_dir = Path(os.environ["PLATFORM_DIR"]).resolve()
    deployment_dir = Path(os.environ["DEPLOYMENT_DIR"]).resolve()
    services = {
        "core": os.environ["CHANGED_CORE"] == "true",
        "web": os.environ["CHANGED_WEB"] == "true",
    }

    if mode == "staging":
        incoming_sha = os.environ["GITHUB_SHA"]
        tag = os.environ["IMAGE_TAG"]
        for service, changed in services.items():
            if changed:
                update_staging_tag(
                    image_path(deployment_dir, service), platform_dir, incoming_sha, tag
                )
        base_branch = "deploy/development"
        title = f"Deploy staging image {tag}"
        body = f"Automated image tag update from qlnt-platform commit {incoming_sha}."
        commit_message = f"Deploy staging image {tag}"
    elif mode == "production":
        for service in ("core", "web"):
            if os.environ[f"PROMOTE_{service.upper()}"] == "true":
                replace_image_tag(
                    image_path(deployment_dir, service),
                    os.environ[f"{service.upper()}_TARGET"],
                )
        base_branch = "deploy/production"
        source_sha = os.environ["SOURCE_SHA"]
        title = "Promote verified staging images to production"
        body = f"Automated promotion of the exact staging image digests for platform commit {source_sha}."
        commit_message = "Promote verified staging images to production"
    else:
        raise SystemExit(f"Unsupported deployment environment: {mode}")

    run(
        ["git", "config", "user.name", "github-actions[bot]"],
        cwd=deployment_dir,
    )
    run(
        ["git", "config", "user.email", "41898282+github-actions[bot]@users.noreply.github.com"],
        cwd=deployment_dir,
    )
    run(
        ["git", "add", "helm-charts/core/values.yaml", "helm-charts/web/values.yaml"],
        cwd=deployment_dir,
    )
    changes = run(["git", "diff", "--cached", "--quiet"], cwd=deployment_dir, check=False)
    if changes.returncode == 0:
        print("Deployment charts already use the requested image tags.")
        return
    if changes.returncode != 1:
        raise SystemExit("Unable to inspect staged Helm changes.")

    update_branch = os.environ["UPDATE_BRANCH"]
    run(["git", "switch", "-c", update_branch], cwd=deployment_dir)
    run(["git", "commit", "-m", commit_message], cwd=deployment_dir)
    run(["git", "push", "origin", update_branch], cwd=deployment_dir)

    repository = f'{os.environ["GITHUB_REPOSITORY_OWNER"]}/qlnt-deploy'
    run(
        [
            "gh", "pr", "create", "--repo", repository, "--base", base_branch,
            "--head", update_branch, "--title", title, "--body", body,
        ],
        cwd=deployment_dir,
    )
    run(
        [
            "gh", "pr", "merge", update_branch, "--repo", repository,
            "--squash", "--delete-branch",
        ],
        cwd=deployment_dir,
    )


if __name__ == "__main__":
    main()
