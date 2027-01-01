States written in Agartha can be part of the highstate of chosen minions, without a change to `top.sls`,
if Salt lets the user run `state.apply` on them. This needs the new module `extras/tops/agartha.py` on
the master. They can also be in any Salt environment, such as `dev` and `prod`, which
`salt.state_environments` can limit.
