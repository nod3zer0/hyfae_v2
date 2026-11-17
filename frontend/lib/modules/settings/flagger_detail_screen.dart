import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../profile/profile_screen.dart';
import 'flagger_widgets.dart';

class FlaggerDetailScreen extends StatelessWidget {
  const FlaggerDetailScreen({super.key, required this.labeler});

  final String labeler;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context).flaggerDetailTitle),
      ),
      body: FlaggerDetailBody(
        labeler: labeler,
        profileBuilder: (pubkey) => ProfileScreen(authorPubkey: pubkey),
      ),
    );
  }
}
