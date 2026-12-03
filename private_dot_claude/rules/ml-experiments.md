---
paths:
  - "exp/**"
  - "experiments/**"
  - "src/exp/**"
---

# ML Experiments

For active modeling, follow the experiment playbook in the `nnc-mode` skill. Use the project's existing experiment layout and config format. Read the nearest baseline before changing it.

When a feature is expected to be identical during training and inference, use the same transformation and fitted parameters. Keep training-only behavior such as augmentation explicit.
