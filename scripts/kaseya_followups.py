"""Create one issue per maintainer-approved Kaseya task, including on retries."""

import json
import os
import re
import subprocess

from kaseya_watch import REVIEWED, ROOT, digest


def approved_tasks(reviews, current):
    if current not in reviews:
        raise ValueError(f"record a decision for snapshot {current} in config/kaseya-followups.json")
    tasks = {}
    for snapshot, review in reviews.items():
        if (
            not review["decision"].strip()
            or type(review["review"]) is not int
            or review["review"] < 1
            or not isinstance(review["tasks"], list)
        ):
            raise ValueError(f"missing review or decision for {snapshot}")
        for task in review["tasks"]:
            key = task["id"]
            marker = f"<!-- lgp-kaseya-task {key} -->"
            if not re.fullmatch(r"[a-z0-9-]+", key) or marker in tasks:
                raise ValueError(f"invalid or duplicate task id {key}")
            criteria = task["acceptance"]
            if (
                not task["title"].strip()
                or not task["scope"].strip()
                or not isinstance(criteria, list)
                or not criteria
                or not all(item.strip() for item in criteria)
            ):
                raise ValueError(f"incomplete task {key}")
            body = "\n".join(
                [
                    marker,
                    "",
                    f"From Kaseya review #{review['review']} (snapshot `{snapshot}`).",
                    "",
                    "## Scope",
                    "",
                    task["scope"],
                    "",
                    "## Acceptance criteria",
                    "",
                    *("- [ ] " + item for item in criteria),
                ]
            )
            tasks[marker] = {"title": task["title"], "body": body}
    return tasks


def load_tasks():
    baseline = json.loads(REVIEWED.read_text())
    reviews = json.loads((ROOT / "config/kaseya-followups.json").read_text())
    return approved_tasks(reviews, digest(baseline["sources"]))


def reconcile(repo, tasks):
    endpoint = f"repos/{repo}/issues"
    query = r""".[] | select(.pull_request == null) | select(.user.login == "github-actions[bot]" or
        .author_association == "OWNER" or .author_association == "MEMBER" or .author_association == "COLLABORATOR")
        | (.body // "") | split("\n")[0]"""
    markers = subprocess.check_output(
        [
            "gh",
            "api",
            "--paginate",
            endpoint + "?state=all&per_page=100",
            "--jq",
            query,
        ],
        text=True,
    ).splitlines()
    for marker, issue in tasks.items():
        if marker not in markers:
            subprocess.run(
                ["gh", "api", endpoint, "--method", "POST", "--input", "-", "--jq", ".html_url"],
                input=json.dumps(issue),
                text=True,
                check=True,
            )


if __name__ == "__main__":
    reconcile(os.environ["GITHUB_REPOSITORY"], load_tasks())
