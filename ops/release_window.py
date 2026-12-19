"""Offline diagnostic for trusted disposable copies, never authority or a drain proof."""
from dataclasses import dataclass
import json
from typing import Optional

import forward_cutover as fw


@dataclass(frozen=True)
class Observation:
    inventory: bytes
    writers: bytes
    constraints: bytes


@dataclass(frozen=True)
class Comparison:
    prior_changes: Optional[int]
    window_changes: int
    attribution: str = 'unknown'


def observe(mounts, state, validator, pins):
    """Use independently supplied current pins, never infer them from history."""
    constraints = fw.compact(pins)
    writers = fw.writer_ids(mounts, state)
    rows = fw.validate(mounts, state, validator, json.loads(constraints))
    fw.require(rows == fw.inventory(mounts, state) and writers == fw.writer_ids(mounts, state),
               'unstable observation')
    return Observation(fw.compact(rows), fw.compact(writers), constraints)


def _files(inventory):
    return {(volume, path): meta for volume, rows in inventory.items() for path, meta in rows.items()}


def _changes(a, b):
    left, right = _files(a), _files(b)
    return sum(left.get(k) != right.get(k) for k in left.keys() | right.keys())


def compare(history, before: Observation, after: Observation):
    """History describes a previous observation, not an instruction to restore it."""
    fw.require(before == after, 'maintenance drift')
    start = json.loads(before.inventory)
    return Comparison(None if history is None else _changes(history, start),
                      _changes(start, json.loads(after.inventory)))
