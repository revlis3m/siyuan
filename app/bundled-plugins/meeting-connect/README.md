# Meeting PC connector

Ships with the revlis3m mods build of SiYuan. On a PC that doesn't have the meeting tools yet, the Meetings button in
the top bar connects this SiYuan to the meeting PC (the PC with the GPU and the meeting worker):

1. On the meeting PC: Meetings - Pair another PC... shows its address and a one-time code.
2. Here: Meetings - Connect to the meeting PC..., enter the address and the code.

The connector pairs this PC (encrypted, see meeting-test/hub.py on the meeting PC), downloads the my-siyuan-mods plugin
from the meeting PC, turns plugins on and restarts the interface. From then on my-siyuan-mods does the work and keeps
itself up to date from the meeting PC; the connector stays idle.
