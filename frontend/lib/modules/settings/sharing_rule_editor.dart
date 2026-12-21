import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';

class RuleEditorResult {
  const RuleEditorResult({
    required this.rule,
    required this.retain,
    required this.subscribe,
  });
  final SharingRule rule;
  final bool retain;
  final bool subscribe;
}

Future<RuleEditorResult?> showSharingRuleEditor(
  BuildContext context, {
  SharingRule? existing,
  required String newId,
}) {
  return showDialog<RuleEditorResult>(
    context: context,
    builder: (_) => _RuleEditorDialog(existing: existing, newId: newId),
  );
}

class _RuleEditorDialog extends ConsumerStatefulWidget {
  const _RuleEditorDialog({this.existing, required this.newId});
  final SharingRule? existing;
  final String newId;

  @override
  ConsumerState<_RuleEditorDialog> createState() => _RuleEditorDialogState();
}

class _RuleEditorDialogState extends ConsumerState<_RuleEditorDialog> {
  late final TextEditingController _id;
  late final TextEditingController _resourceValue;
  late final TextEditingController _audienceValue;
  late final TextEditingController _people;
  late final TextEditingController _trustTag;
  late final TextEditingController _trustThreshold;
  late final TextEditingController _maxAgeDays;
  late final TextEditingController _maxObjectMb;
  late final TextEditingController _limitItems;
  late final TextEditingController _limitBytesMb;
  late final TextEditingController _limitWindowHours;
  late final TextEditingController _poolItems;
  late final TextEditingController _poolBytesMb;
  late final TextEditingController _poolWindowHours;

  late String _scope;
  late String _plane;
  late String _audience;
  late bool _discover;
  late bool _serve;
  late bool _mirror;
  bool _perRequester = false;
  bool _retain = false;
  bool _subscribe = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final rule = widget.existing;
    _id = TextEditingController(text: rule?.id ?? widget.newId);
    _resourceValue = TextEditingController(text: rule?.resource.value ?? '');
    _audienceValue = TextEditingController(text: rule?.audience.value ?? '');
    _people = TextEditingController(
      text: rule?.audience.people.join(',') ?? '',
    );
    _trustTag = TextEditingController(
      text: rule?.audience.tags.firstOrNull ?? '',
    );
    _trustThreshold = TextEditingController(
      text: rule == null
          ? '80'
          : (rule.audience.minimumTrust * 100).round().toString(),
    );
    _maxAgeDays = TextEditingController(
      text: rule == null || rule.resource.maxAgeSeconds == 0
          ? ''
          : '${rule.resource.maxAgeSeconds ~/ 86400}',
    );
    _maxObjectMb = TextEditingController(
      text: rule == null || rule.resource.maxObjectBytes == 0
          ? ''
          : '${rule.resource.maxObjectBytes ~/ (1024 * 1024)}',
    );
    final limit = rule?.limit ?? const RuleLimit();
    _limitItems = TextEditingController(
      text: limit.items == 0 ? '' : '${limit.items}',
    );
    _limitBytesMb = TextEditingController(
      text: limit.bytes == 0 ? '' : '${limit.bytes ~/ (1024 * 1024)}',
    );
    _limitWindowHours = TextEditingController(
      text: limit.windowSeconds == 0 ? '' : '${limit.windowSeconds ~/ 3600}',
    );
    _poolItems = TextEditingController(
      text: limit.poolItems == 0 ? '' : '${limit.poolItems}',
    );
    _poolBytesMb = TextEditingController(
      text: limit.poolBytes == 0 ? '' : '${limit.poolBytes ~/ (1024 * 1024)}',
    );
    _poolWindowHours = TextEditingController(
      text: limit.poolWindowSeconds == 0
          ? ''
          : '${limit.poolWindowSeconds ~/ 3600}',
    );
    _scope = rule?.resource.scope ?? 'own';
    _plane = rule?.resource.plane ?? '';
    _audience = rule?.audience.kind ?? 'followers';
    _discover = rule?.discover ?? true;
    _serve = rule?.serve ?? true;
    _mirror = rule?.mirror ?? false;
    _perRequester = limit.perRequester;
  }

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _id,
      _resourceValue,
      _audienceValue,
      _people,
      _trustTag,
      _trustThreshold,
      _maxAgeDays,
      _maxObjectMb,
      _limitItems,
      _limitBytesMb,
      _limitWindowHours,
      _poolItems,
      _poolBytesMb,
      _poolWindowHours,
    ]) {
      controller.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(
        widget.existing == null ? l10n.sharingAddRule : l10n.sharingEditRule,
      ),
      content: SizedBox(
        width: 680,
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              _text(_id, l10n.sharingRuleId),
              Row(
                children: <Widget>[
                  Expanded(child: _scopeDropdown(l10n)),
                  const SizedBox(width: HyfaeTokens.space3),
                  Expanded(child: _planeDropdown(l10n)),
                ],
              ),
              if (_scope != 'all' && _scope != 'own')
                _text(_resourceValue, l10n.sharingResourceValue),
              Row(
                children: <Widget>[
                  Expanded(child: _text(_maxAgeDays, l10n.sharingMaxAgeDays)),
                  const SizedBox(width: HyfaeTokens.space3),
                  Expanded(child: _text(_maxObjectMb, l10n.sharingMaxObjectMb)),
                ],
              ),
              _audienceDropdown(l10n),
              if (_audience == 'people')
                _text(_people, l10n.sharingAudiencePeople),
              if (_audience == 'local-group' || _audience == 'circle')
                _text(_audienceValue, l10n.sharingAudienceValue),
              if (_audience == 'trusted') ...<Widget>[
                _text(_trustTag, l10n.sharingTrustedTag),
                _text(_trustThreshold, l10n.sharingTrustThreshold),
              ],
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.sharingDiscover),
                value: _discover,
                onChanged: (value) => setState(() => _discover = value),
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.sharingServe),
                value: _serve,
                onChanged: (value) => setState(() => _serve = value),
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.sharingMirror),
                subtitle: Text(l10n.sharingMirrorWarning),
                value: _mirror,
                onChanged: (value) => setState(() => _mirror = value),
              ),
              if (_scope == 'own' ||
                  _scope == 'author' ||
                  _scope == 'tag' ||
                  _scope == 'thread') ...<Widget>[
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.sharingKeep),
                  value: _retain,
                  onChanged: (value) => setState(() => _retain = value),
                ),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.sharingSubscribe),
                  value: _subscribe,
                  onChanged: (value) => setState(() => _subscribe = value),
                ),
              ],
              const Divider(),
              Text(l10n.sharingLimits, style: HyfaeText.heading),
              Row(
                children: <Widget>[
                  Expanded(child: _text(_limitItems, l10n.sharingLimitItems)),
                  const SizedBox(width: HyfaeTokens.space3),
                  Expanded(
                    child: _text(_limitBytesMb, l10n.sharingLimitBytesMb),
                  ),
                  const SizedBox(width: HyfaeTokens.space3),
                  Expanded(
                    child: _text(
                      _limitWindowHours,
                      l10n.sharingLimitWindowHours,
                    ),
                  ),
                ],
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.sharingPerRequester),
                value: _perRequester,
                onChanged: (value) => setState(() => _perRequester = value),
              ),
              if (_perRequester)
                Row(
                  children: <Widget>[
                    Expanded(child: _text(_poolItems, l10n.sharingPoolItems)),
                    const SizedBox(width: HyfaeTokens.space3),
                    Expanded(
                      child: _text(_poolBytesMb, l10n.sharingPoolBytesMb),
                    ),
                    const SizedBox(width: HyfaeTokens.space3),
                    Expanded(
                      child: _text(
                        _poolWindowHours,
                        l10n.sharingPoolWindowHours,
                      ),
                    ),
                  ],
                ),
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                  child: Text(
                    _error!,
                    style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
                  ),
                ),
            ],
          ),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.sharingCancel),
        ),
        FilledButton(onPressed: _apply, child: Text(l10n.sharingApply)),
      ],
    );
  }

  Widget _text(TextEditingController controller, String label) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: TextField(
        controller: controller,
        decoration: InputDecoration(labelText: label, isDense: true),
      ),
    );
  }

  Widget _scopeDropdown(AppLocalizations l10n) {
    return DropdownButtonFormField<String>(
      initialValue: _scope,
      decoration: InputDecoration(labelText: l10n.sharingResourceScope),
      items: <DropdownMenuItem<String>>[
        for (final scope in <String>[
          'all',
          'own',
          'author',
          'tag',
          'thread',
          'event',
          'media',
        ])
          DropdownMenuItem(value: scope, child: Text(scope)),
      ],
      onChanged: (value) => setState(() => _scope = value ?? 'all'),
    );
  }

  Widget _planeDropdown(AppLocalizations l10n) {
    return DropdownButtonFormField<String>(
      initialValue: _plane,
      decoration: InputDecoration(labelText: l10n.sharingResourcePlane),
      items: <DropdownMenuItem<String>>[
        DropdownMenuItem(value: '', child: Text(l10n.sharingPlaneAll)),
        DropdownMenuItem(value: 'events', child: Text(l10n.sharingPlaneEvents)),
        DropdownMenuItem(value: 'media', child: Text(l10n.sharingPlaneMedia)),
      ],
      onChanged: (value) => setState(() => _plane = value ?? ''),
    );
  }

  Widget _audienceDropdown(AppLocalizations l10n) {
    const kinds = <String>[
      'everyone',
      'known',
      'unknown',
      'distrusted',
      'followers',
      'following',
      'mutual',
      'contributors',
      'family',
      'trusted',
      'people',
      'local-group',
      'circle',
    ];
    return DropdownButtonFormField<String>(
      initialValue: _audience,
      decoration: InputDecoration(labelText: l10n.sharingAudienceKind),
      items: <DropdownMenuItem<String>>[
        for (final kind in kinds)
          DropdownMenuItem(value: kind, child: Text(kind)),
      ],
      onChanged: (value) => setState(() => _audience = value ?? 'everyone'),
    );
  }

  void _apply() {
    final l10n = AppLocalizations.of(context);
    final id = _id.text.trim();
    final resourceValue = _resourceValue.text.trim();
    final people = _people.text
        .split(',')
        .map((value) => value.trim())
        .where((value) => value.isNotEmpty)
        .toList(growable: false);
    final trustTag = _trustTag.text.trim();
    final trustPercent = int.tryParse(_trustThreshold.text.trim()) ?? -1;
    final items = int.tryParse(_limitItems.text.trim()) ?? 0;
    final bytesMb = int.tryParse(_limitBytesMb.text.trim()) ?? 0;
    final windowHours = int.tryParse(_limitWindowHours.text.trim()) ?? 0;
    final poolItems = int.tryParse(_poolItems.text.trim()) ?? 0;
    final poolBytesMb = int.tryParse(_poolBytesMb.text.trim()) ?? 0;
    final poolWindowHours = int.tryParse(_poolWindowHours.text.trim()) ?? 0;
    final error = _validate(
      id: id,
      resourceValue: resourceValue,
      people: people,
      trustTag: trustTag,
      trustPercent: trustPercent,
      items: items,
      bytesMb: bytesMb,
      windowHours: windowHours,
      poolItems: poolItems,
      poolBytesMb: poolBytesMb,
      poolWindowHours: poolWindowHours,
    );
    if (error != null) {
      setState(() => _error = l10n.sharingInvalidForm(error));
      return;
    }
    final threshold = _audience == 'trusted' ? trustPercent / 100 : 0.0;
    final rule = SharingRule(
      id: id,
      enabled: widget.existing?.enabled ?? true,
      resource: ResourceSelector(
        scope: _scope,
        value: resourceValue,
        plane: _plane,
        maxAgeSeconds: (int.tryParse(_maxAgeDays.text.trim()) ?? 0) * 86400,
        maxObjectBytes:
            (int.tryParse(_maxObjectMb.text.trim()) ?? 0) * 1024 * 1024,
      ),
      audience: AudienceSelector(
        kind: _audience,
        value: _audienceValue.text.trim(),
        people: people,
        tags: trustTag.isEmpty ? const <String>[] : <String>[trustTag],
        minimumTrust: threshold,
      ),
      discover: _discover,
      serve: _serve,
      mirror: _mirror,
      limit: RuleLimit(
        items: items,
        bytes: bytesMb * 1024 * 1024,
        windowSeconds: windowHours * 3600,
        perRequester: _perRequester,
        poolItems: poolItems,
        poolBytes: poolBytesMb * 1024 * 1024,
        poolWindowSeconds: poolWindowHours * 3600,
      ),
    );
    Navigator.of(
      context,
    ).pop(RuleEditorResult(rule: rule, retain: _retain, subscribe: _subscribe));
  }

  String? _validate({
    required String id,
    required String resourceValue,
    required List<String> people,
    required String trustTag,
    required int trustPercent,
    required int items,
    required int bytesMb,
    required int windowHours,
    required int poolItems,
    required int poolBytesMb,
    required int poolWindowHours,
  }) {
    if (id.isEmpty) return 'rule ID is required';
    if (_scope != 'all' && _scope != 'own' && resourceValue.isEmpty) {
      return 'resource value is required for this scope';
    }
    if (_audience == 'people' && people.isEmpty) {
      return 'at least one pubkey is required';
    }
    if ((_audience == 'local-group' || _audience == 'circle') &&
        _audienceValue.text.trim().isEmpty) {
      return 'audience ID is required';
    }
    if (_audience == 'trusted' &&
        (trustTag.isEmpty || trustPercent < 1 || trustPercent > 100)) {
      return 'trusted audience needs a tag and a 1–100 threshold';
    }
    if ((items > 0) != (bytesMb > 0) || (items > 0 && windowHours <= 0)) {
      return 'item and byte caps need each other and a positive window';
    }
    if (!_perRequester && (poolItems > 0 || poolBytesMb > 0)) {
      return 'outer pools require per-requester limits';
    }
    if (_perRequester &&
        ((poolItems > 0) != (poolBytesMb > 0) ||
            (poolItems > 0 && poolWindowHours <= 0))) {
      return 'pool item and byte caps need each other and a positive window';
    }
    return null;
  }
}

Future<void> showSharingSimulator(BuildContext context) {
  return showDialog<void>(
    context: context,
    builder: (_) => const _SimulatorDialog(),
  );
}

class _SimulatorDialog extends ConsumerStatefulWidget {
  const _SimulatorDialog();

  @override
  ConsumerState<_SimulatorDialog> createState() => _SimulatorDialogState();
}

class _SimulatorDialogState extends ConsumerState<_SimulatorDialog> {
  final _requester = TextEditingController();
  final _id = TextEditingController();
  final _author = TextEditingController();
  final _tag = TextEditingController();
  final _bytes = TextEditingController();
  int _class = 1;
  SimulationResult? _result;
  String? _error;
  bool _running = false;

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _requester,
      _id,
      _author,
      _tag,
      _bytes,
    ]) {
      controller.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(l10n.sharingSimulator),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              TextField(
                controller: _requester,
                decoration: InputDecoration(labelText: l10n.sharingRequester),
              ),
              DropdownButtonFormField<int>(
                initialValue: _class,
                decoration: InputDecoration(
                  labelText: l10n.sharingRequestClass,
                ),
                items: <DropdownMenuItem<int>>[
                  DropdownMenuItem(
                    value: 0,
                    child: Text(l10n.sharingClassDiscovery),
                  ),
                  DropdownMenuItem(
                    value: 1,
                    child: Text(l10n.sharingClassEvents),
                  ),
                  DropdownMenuItem(
                    value: 2,
                    child: Text(l10n.sharingClassMedia),
                  ),
                ],
                onChanged: (value) => setState(() => _class = value ?? 1),
              ),
              TextField(
                controller: _id,
                decoration: InputDecoration(
                  labelText: _class == 2
                      ? l10n.sharingMediaId
                      : l10n.sharingEventId,
                ),
              ),
              TextField(
                controller: _author,
                decoration: InputDecoration(
                  labelText: l10n.sharingResourceAuthor,
                ),
              ),
              TextField(
                controller: _tag,
                decoration: InputDecoration(labelText: l10n.sharingResourceTag),
              ),
              TextField(
                controller: _bytes,
                decoration: InputDecoration(
                  labelText: l10n.sharingResourceBytes,
                ),
                keyboardType: TextInputType.number,
              ),
              if (_running)
                const Padding(
                  padding: EdgeInsets.all(HyfaeTokens.space3),
                  child: Center(child: CircularProgressIndicator()),
                ),
              if (_error != null)
                Text(
                  _error!,
                  style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
                ),
              if (_result != null) ...<Widget>[
                const Divider(),
                Text(l10n.sharingSimulationResult, style: HyfaeText.heading),
                Text(_result!.decision.explanation),
                Text(l10n.sharingDecisionReason(_result!.decision.reason)),
                Text(
                  _result!.rule == null
                      ? l10n.sharingNoMatchedRule
                      : l10n.sharingActivityRule(_result!.rule!.id),
                ),
                if (_class != 0)
                  Text(
                    l10n.sharingDecisionAllowance(
                      _result!.decision.content.items,
                      formatSharingBytes(_result!.decision.content.bytes),
                    ),
                  )
                else
                  Text(
                    l10n.sharingDiscoverAllowed(_result!.decision.locations),
                  ),
              ],
            ],
          ),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.sharingCancel),
        ),
        FilledButton(
          onPressed: _running ? null : _simulate,
          child: Text(l10n.sharingSimulate),
        ),
      ],
    );
  }

  Future<void> _simulate() async {
    final l10n = AppLocalizations.of(context);
    if (_requester.text.trim().isEmpty) {
      setState(() => _error = l10n.sharingInvalidForm('requester is required'));
      return;
    }
    setState(() {
      _running = true;
      _error = null;
      _result = null;
    });
    try {
      final result = await ref
          .read(sharingServiceProvider)
          .simulate(
            ServeRequest(
              requester: _requester.text.trim(),
              requestClass: _class,
              resource: ServeResource(
                eventId: _class == 2 ? '' : _id.text.trim(),
                mediaSha256: _class == 2 ? _id.text.trim() : '',
                author: _author.text.trim(),
                tags: _tag.text.trim().isEmpty
                    ? const <String>[]
                    : <String>[_tag.text.trim()],
                bytes: int.tryParse(_bytes.text.trim()) ?? 0,
              ),
              requestedBytes: int.tryParse(_bytes.text.trim()) ?? 0,
            ),
          );
      if (mounted) setState(() => _result = result);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _running = false);
    }
  }
}
