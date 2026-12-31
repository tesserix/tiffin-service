# Android test builds

Open **Actions → Android test APKs** and choose the latest successful main run.
Sign in to GitHub to download the two standalone ARM64 APKs under Artifacts.
Each push to main builds both apps. Manual builds are available from Run workflow
after the workflow lands on main. Artifacts expire after 30 days.

**These builds use live Mother’s Den data.** Use authorized test accounts.
Orders, payments and staff actions affect the real service.

Install one APK at a time. Both apps use the same Cognito Google callback
(`app.tesserix.tiffin://callback`), so Android could send the result to the
wrong app if both are installed. Uninstall before switching or updating.
Each job signs its APK with a disposable key and lists its SHA-256 in the run summary.

- **mothersden-customer.apk** — Browse the menu, then use Account → Continue
  with Google. Check that Orders and Rewards open and Work is absent.
- **mothersden-admin.apk** — Use Continue with Google. Open Home. Owners
  should see a dashboard, service, planning and business tools. Check the
  menu for a future date, customer search, finance and inventory reports.
  Chefs should see kitchen tools and drivers should see deliveries. Verify
  a regular customer sees only the account screen. Test Android Back from
  a tool, sign out, then reopen and check that protected screens are gone.

Use a controlled environment for write tests. Do not change live orders,
permissions or settings just to verify navigation.
