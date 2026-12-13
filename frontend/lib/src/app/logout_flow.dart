/// The two halves of logging out, shared by every surface that offers it
/// (live report 2026-10-29: the only way out of a session was menu -> Account
/// -> the bottom of a list, and even that one, once taken, left the reader
/// stranded on the account screen above the gate it had just asked for).
///
/// Two helpers rather than one function so a caller with its own "working"
/// state can flip it between the answer and the close - a cancel must never
/// paint "closing the node" over a session that is still open.
///
/// The stranded-route half deserves the longer explanation. A real log out is
/// `hy_shutdown` followed by a credential-less boot, and that boot's answer
/// (`locked`) is a failure state, so `app.dart` KEEPS the inert placeholder
/// engine rather than installing a new one - deliberately, so a mistyped
/// passphrase at the gate survives the retry. But the ProviderScope is keyed
/// by the engine object, an engine that is kept is a scope that does not
/// rebuild, and MaterialApp's Navigator lives just fine through all of it:
/// the home slot swaps to the gate while every route pushed above it - the
/// account sheet this was tapped from, the menu that carried the tap - stays
/// exactly where it was, on top of a lock screen the reader can no longer see.
/// So whoever closes the session also unwinds the stack, and it has to be the
/// caller: only the caller still knows which navigator its own route is in.
library;

import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../core/ffi/identity_mode_seam.dart';
import 'app_control.dart';

/// The asking half, in the confirm's own words. Returns the reader's answer,
/// false included, so a caller's next line is about the close rather than
/// about re-reading a nullable.
Future<bool> askLogOut(BuildContext context) async {
  final AppLocalizations l10n = AppLocalizations.of(context);
  final bool? confirmed = await showDialog<bool>(
    context: context,
    builder: (BuildContext dialogContext) => AlertDialog(
      title: Text(l10n.accountLogOutConfirmTitle),
      content: Text(l10n.accountLogOutConfirmBody),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(dialogContext).pop(false),
          child: Text(l10n.commonCancel),
        ),
        FilledButton(
          onPressed: () => Navigator.of(dialogContext).pop(true),
          child: Text(l10n.accountLogOutRow),
        ),
      ],
    ),
  );
  return confirmed ?? false;
}

/// The closing half: stops the node, then unwinds the caller's stack back to
/// its first route - which a real log out has just turned into the account
/// gate, so the reader lands on the unlock screen instead of on one of the
/// routes that survived above it (see the library comment).
///
/// Takes the navigator rather than a context on purpose: the lookup has to
/// happen on the caller's side of the close, because a successful close
/// unmounts the very route the caller was built in (the shell is home no
/// more), and a context consulted after that is a dead ancestor lookup. An
/// [AppControl] rather than a `ref` for the same reason - the call may
/// outlive the element that read it. A refusal (an unwired scope in a test
/// tree) propagates before anything is popped: where the reader stood is
/// exactly where a failed close leaves them.
Future<void> closeSession(AppControl control, NavigatorState navigator) async {
  // The ask goes down BEFORE the node stops (auth-login ticket 01). A close
  // interrupted between the two - the tab closed mid-way, a shutdown that
  // throws, a reload that wins the race - then fails toward the lock screen
  // rather than toward a session the reader already asked to leave. The
  // web glue keeps that note in its own IndexedDB and consults it on the next
  // boot instead of reaching for the identity stored there; the native tier's
  // body is empty, because there the key store already refuses a
  // credential-less boot, which is why log out has always landed on the gate
  // off the browser and why this must not change how that reads.
  // Since ADR 0044 the same call also destroys the passphrases this browser was
  // allowed to keep, which is what stops a saved sign-in opening the account the
  // reader just asked to leave. Nothing here says so twice on purpose: log out
  // has one door, and a second revoke in this file would be a second place for
  // "signed out" to mean something different.
  await holdSession();
  await control.logOut();
  if (navigator.mounted) {
    navigator.popUntil((Route<dynamic> route) => route.isFirst);
  }
}

/// Deletes the active account's local data, then unwinds routes for the same
/// reason as [closeSession]. [AppControl.deleteAccount] owns session hold,
/// engine shutdown, storage deletion, and the return to the account gate.
Future<void> deleteSessionAccount(
  AppControl control,
  NavigatorState navigator,
  String pubkey,
) async {
  await control.deleteAccount(pubkey);
  if (navigator.mounted) {
    navigator.popUntil((Route<dynamic> route) => route.isFirst);
  }
}
