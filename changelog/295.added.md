The new pages **States** and **Pillar** show the files in the `file_roots` and `pillar_roots` of the Salt
master, if Salt lets the user read them. Users can also write states there, with the files that those
use, and pillar for chosen minions. Salt gets them once the master has the module
`extras/fileserver/agartha.py` and the current `extras/pillar/agartha.py`; see **States and pillar** in
the README, also for how to keep Salt from storing the pillar files that people look at.
