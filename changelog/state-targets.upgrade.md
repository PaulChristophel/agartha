If the Salt master already has `extras/pillar/agartha.py` with `written_pillar: true` or `extras/tops/agartha.py`,
replace them with the current ones and restart the master after you updated Agartha. The old ones ignore
inventories, pillar environments and targets other than IDs and patterns.
