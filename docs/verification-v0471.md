# Global Travel Hotfix verification

The published v0.4.7 frontend referenced `/global-travel.js` but its HTTP dispatcher could return 404 for that URL. The owner confirmed the one-line fix in a locally built Windows runtime and enrolled the HP laptop on the production Travel Hub without resetting the household.

- The HTTP regression parses both served HTML pages and checks that each referenced local script returns HTTP 200, a JavaScript content type and the embedded asset bytes.
- The Chromium workflow uses two local applications and a disposable PHP/MySQL hub over HTTPS. It clicks through enrolment, guest admission, discovery, departure, recall and return. It checks the original resident ID and private memory after return.
- The upgrade workflow exercises published v0.4.7 state and the new Windows upgrade helper. A separate fixture uses the new version parser with a v0.4.7 identity to exercise verified installer handoff and rollback. Published v0.4.7 does not recognise four-component release tags. Its first hotfix installation is manual.
- Android build verification checks both package IDs, version code and version name and records the public certificate. A separately signed emulator fixture checks installation beside v0.4.7 and encrypted identity restoration.

The production portal deployment and its database name fix are independent of the application. The local CI fixture is pinned to the deployed portal source.
