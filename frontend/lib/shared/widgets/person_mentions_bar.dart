import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/search/search_screen.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import 'person_mention_picker.dart';

/// People explicitly chosen for the outgoing p tags. Selection is local to a
/// composer and distinct from the existing reference-to-another-post field.
class PersonMentionsController extends ChangeNotifier {
  final Map<String, PersonHit> _people = <String, PersonHit>{};

  List<PersonHit> get people => List<PersonHit>.unmodifiable(_people.values);
  List<String> get pubkeys => List<String>.unmodifiable(_people.keys);

  void add(PersonHit person) {
    if (person.pubkey.isEmpty) return;
    _people[person.pubkey] = person;
    notifyListeners();
  }

  void remove(String pubkey) {
    if (_people.remove(pubkey) != null) notifyListeners();
  }

  void clear() {
    if (_people.isEmpty) return;
    _people.clear();
    notifyListeners();
  }
}

/// Cursor-safe mention insertion. A selected range is never deleted, and an
/// invalid/stale caret falls back to the end instead of replacing the draft.
TextEditingValue insertPersonMention(
  TextEditingValue current,
  PersonHit person,
) {
  final offset = current.selection.isValid && current.selection.isCollapsed
      ? current.selection.baseOffset.clamp(0, current.text.length)
      : current.text.length;
  final label = person.name.trim().isEmpty
      ? '@${npub.shortPubkey(person.pubkey)}'
      : '@${person.name.trim()}';
  final needsLeadingSpace =
      offset > 0 && !RegExp(r'\s').hasMatch(current.text[offset - 1]);
  final needsTrailingSpace =
      offset == current.text.length ||
      !RegExp(r'\s').hasMatch(current.text[offset]);
  final insertion =
      '${needsLeadingSpace ? ' ' : ''}$label${needsTrailingSpace ? ' ' : ''}';
  return TextEditingValue(
    text: current.text.replaceRange(offset, offset, insertion),
    selection: TextSelection.collapsed(offset: offset + insertion.length),
  );
}

class PersonMentionsBar extends ConsumerStatefulWidget {
  const PersonMentionsBar({
    super.key,
    required this.controller,
    required this.textController,
    this.focusNode,
  });

  final PersonMentionsController controller;
  final TextEditingController textController;
  final FocusNode? focusNode;

  @override
  ConsumerState<PersonMentionsBar> createState() => _PersonMentionsBarState();
}

class _PersonMentionsBarState extends ConsumerState<PersonMentionsBar> {
  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_changed);
  }

  @override
  void didUpdateWidget(PersonMentionsBar oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.controller != widget.controller) {
      oldWidget.controller.removeListener(_changed);
      widget.controller.addListener(_changed);
    }
  }

  @override
  void dispose() {
    widget.controller.removeListener(_changed);
    super.dispose();
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  Future<void> _pick() async {
    final person = await PersonMentionPicker.show(context);
    if (!mounted || person == null) return;
    widget.textController.value = insertPersonMention(
      widget.textController.value,
      person,
    );
    widget.controller.add(person);
    widget.focusNode?.requestFocus();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Align(
      alignment: Alignment.centerLeft,
      child: Wrap(
        crossAxisAlignment: WrapCrossAlignment.center,
        spacing: HyfaeTokens.space2,
        runSpacing: HyfaeTokens.space1,
        children: <Widget>[
          IconButton(
            tooltip: l10n.peoplePickerTitle,
            onPressed: _pick,
            icon: const Icon(Icons.alternate_email, size: 20),
          ),
          for (final person in widget.controller.people)
            Chip(
              materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
              label: Text(
                person.name.isEmpty
                    ? npub.shortPubkey(person.pubkey)
                    : person.name,
                style: HyfaeText.label,
              ),
              deleteIcon: const Icon(Icons.close, size: 16),
              onDeleted: () => widget.controller.remove(person.pubkey),
            ),
        ],
      ),
    );
  }
}
