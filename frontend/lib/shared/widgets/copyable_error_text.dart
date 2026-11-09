import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/hyfae_tokens.dart';

/// An operation failure shown inside a [SnackBar].
///
/// The complete message remains selectable, and the adjacent action puts that
/// exact string on the clipboard without replacing the error with a second
/// confirmation snackbar.
class CopyableErrorText extends StatelessWidget {
  const CopyableErrorText(this.message, {super.key});

  final String message;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    final TextStyle textStyle = theme.snackBarTheme.contentTextStyle ??
        HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textPrimary);
    final Color foreground = textStyle.color ?? theme.colorScheme.onSurface;

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Expanded(
          child: SelectableText(
            message,
            style: textStyle,
          ),
        ),
        const SizedBox(width: HyfaeTokens.space1),
        Semantics(
          label: AppLocalizations.of(context).engineFailedCopy,
          button: true,
          container: true,
          explicitChildNodes: true,
          child: IconButton(
            tooltip: AppLocalizations.of(context).engineFailedCopy,
            color: foreground,
            onPressed: () {
              Clipboard.setData(ClipboardData(text: message));
            },
            icon: const Icon(Icons.copy_outlined),
          ),
        ),
      ],
    );
  }
}
