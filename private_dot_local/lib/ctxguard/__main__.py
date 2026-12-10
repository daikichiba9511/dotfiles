"""Module and wrapper entrypoint for ctxguard."""

from __future__ import annotations

import sys
from pathlib import Path

if __package__ in (None, ""):
    _pkg_dir = str(Path(__file__).resolve().parent)
    _lib_dir = str(Path(__file__).resolve().parent.parent)
    if sys.path and sys.path[0] == _pkg_dir:
        sys.path[0] = _lib_dir
    elif _lib_dir not in sys.path:
        sys.path.insert(0, _lib_dir)

from ctxguard.cli import main  # noqa: E402

if __name__ == "__main__":
    raise SystemExit(main())
