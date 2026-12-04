"""Evaluate the tenant dictionary and project destinations inside the guard."""
import json
import re
import unicodedata
from pathlib import Path
from typing import NamedTuple

from chat import unique


def invalid():
    raise ValueError("invalid guard policy")


def keys(obj, expected):
    if not isinstance(obj, dict) or obj.keys() != expected:
        invalid()


def identifier(value):
    return isinstance(value, str) and 0 < len(value) <= 256 and value == value.strip() and all(ch.isprintable() for ch in value)


def canonical(value):
    folded = unicodedata.normalize("NFKC", value).casefold()
    return " ".join("".join(c for c in folded if unicodedata.category(c) != "Cf").split())


def strings(values, limit):
    if not isinstance(values, list) or len(values) > limit or not all(identifier(v) for v in values):
        invalid()
    return values


def phrases(values, limit):
    normalized = [canonical(v) for v in strings(values, limit)]
    if not all(normalized) or len(set(normalized)) != len(normalized):
        invalid()
    return normalized


class ProjectRules(NamedTuple):
    names: dict
    public: set
    restricted: set
    terms: list


class Policy:
    def __init__(self, document, destinations):
        keys(document, {"version", "tenants"})
        if type(document["version"]) is not int or document["version"] != 1:
            invalid()
        tenants = document["tenants"]
        if not isinstance(tenants, dict) or len(tenants) > 1024:
            invalid()
        self.tenants = {}
        for tenant, rules in tenants.items():
            keys(rules, {"names", "workspace", "projects"})
            if not identifier(tenant) or not isinstance(rules["names"], dict) or len(rules["names"]) > 256:
                invalid()
            names = {}
            for raw, exceptions in rules["names"].items():
                name, = phrases([raw], 1)
                if name in names:
                    invalid()
                contexts = phrases(exceptions, 16)
                if any(name not in phrase or name == phrase for phrase in contexts):
                    invalid()
                names[name] = [re.compile(r"(?<!\w)" + re.escape(phrase) + r"(?!\w)") for phrase in contexts]
            workspace = set(strings(rules["workspace"], 1))
            if not workspace <= destinations & {"local:hashing"}:
                invalid()
            projects = {}
            if not isinstance(rules["projects"], dict) or len(rules["projects"]) > 4096:
                invalid()
            for project, row in rules["projects"].items():
                keys(row, {"public", "restricted", "terms"})
                public = set(strings(row["public"], 128))
                restricted = set(strings(row["restricted"], 128))
                if not identifier(project) or not restricted <= public <= destinations:
                    invalid()
                projects[project] = (public, restricted, phrases(row["terms"], 128))
            self.tenants[tenant] = names, workspace, projects

    def rules(self, scope):
        keys(scope, {"tenant", "project"})
        tenant, project = scope["tenant"], scope["project"]
        if not identifier(tenant) or tenant not in self.tenants:
            return None
        names, workspace, projects = self.tenants[tenant]
        if project == "":
            return ProjectRules(names, workspace, set(), [])
        if not identifier(project) or project not in projects:
            return None
        return ProjectRules(names, *projects[project])

    @staticmethod
    def decide(rules, destination, texts, counts):
        names, public, restricted, terms = rules
        # The peer may concatenate adjacent fields. Check both the text and
        # its fragments. A phrase exception covers only its own occurrence.
        inputs = list(texts)
        if len(texts) > 1:
            inputs.extend(("".join(texts), " ".join(texts)))
        for raw in inputs:
            text = canonical(raw)
            for name, exceptions in names.items():
                if name not in text:
                    continue
                # Mask only the configured name inside a matched public phrase.
                # Every other dictionary name and detector keeps the original.
                remaining = text
                for pattern in exceptions:
                    remaining = pattern.sub(lambda m: m.group().replace(name, "\x00"), remaining)
                if name in remaining:
                    counts["tenant_name"] += 1
            if any(term in text for term in terms):
                counts["project_term"] += 1
        if any(category != "project_term" for category in counts):
            return False
        return destination in (restricted if counts["project_term"] else public)


class PolicyFile:
    def __init__(self, path, destinations):
        self.path = Path(path)
        self.destinations = destinations
        self.raw = None
        self.get()

    def get(self):
        # Open on each decision so a projected Secret update or removal takes
        # effect before the next call. A bad replacement never uses stale rules.
        with self.path.open("rb") as handle:
            raw = handle.read(1048577)
        if len(raw) > 1048576:
            invalid()
        if self.raw != raw:
            policy = Policy(json.loads(raw, object_pairs_hook=unique), self.destinations)
            self.policy, self.raw = policy, raw
        return self.policy
