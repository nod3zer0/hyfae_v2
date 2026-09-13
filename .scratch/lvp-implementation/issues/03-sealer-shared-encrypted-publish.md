# 03: Sealer — shared encrypted publish

**What to build:** One reusable primitive for "encrypt this, gift-wrap it, publish it" — the sequence every module that needs private delivery (friendship, and later anything else) currently either has to reimplement or, worse, actually does reimplement inline today. Any module needing to send an encrypted message to a specific recipient calls this one primitive; it does not construct the encryption/gift-wrap/publish sequence itself.

**Blocked by:** 02 (needs a signer to encrypt and sign with)

**Status:** ready-for-agent

- [ ] A module can send an encrypted message to a recipient's public key through one call, without itself touching encryption or gift-wrap construction.
- [ ] The recipient can decrypt and read the message using their own signer.
- [ ] Two different modules needing private delivery both go through this same primitive rather than each having their own copy of the sequence.
- [ ] Sending an encrypted message end-to-end between two local identities is demonstrable without any module-specific code beyond calling the primitive.
