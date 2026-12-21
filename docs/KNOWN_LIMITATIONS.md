# Known limitations from this validation

- The workspace is Windows-only for this run. Linux runtime, namespaces, NFQUEUE, and lab rollback were not exercised.
- Browser capture used the existing dedicated loopback test scenario. This does not validate every adapter, packet type, offload behavior, or sustained capture load.
- VPN provider discovery is covered by browser and automated checks; this run did not connect, disconnect, or reconfigure a user VPN, nor verify simultaneous inner and outer capture.
- The automated research and parser scenarios do not establish live endpoint acceptance, full historical method reproduction, or effectiveness against an ISP.
- Git metadata was absent, preventing a Git status check or repository recovery commit. Existing files were left in place; generated Go caches were created inside the workspace to work around inaccessible default caches.
