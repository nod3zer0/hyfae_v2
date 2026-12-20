import 'package:flutter/foundation.dart';

Map<String, Object?> _map(Object? value) =>
    (value as Map? ?? <String, Object?>{}).cast<String, Object?>();
String _string(Object? value) => value?.toString() ?? '';
int _int(Object? value) => (value as num?)?.toInt() ?? 0;
List<Object?> _list(Object? value) => value as List<Object?>? ?? const [];

@immutable
class NetworkPerson {
  const NetworkPerson({required this.pubkey, required this.distance});
  factory NetworkPerson.fromJson(Map<String, Object?> json) => NetworkPerson(
    pubkey: _string(json['pubkey']),
    distance: _int(json['distance']),
  );
  final String pubkey;
  final int distance;
}

@immutable
class PersonReportLabel {
  const PersonReportLabel({
    required this.subjectPubkey,
    required this.labelerPubkey,
    required this.namespace,
    required this.value,
    required this.reason,
    required this.createdAt,
    required this.eventId,
  });
  factory PersonReportLabel.fromJson(Map<String, Object?> json) =>
      PersonReportLabel(
        subjectPubkey: _string(json['subjectPubkey']),
        labelerPubkey: _string(json['labelerPubkey']),
        namespace: _string(json['namespace']),
        value: _string(json['value']),
        reason: _string(json['reason']),
        createdAt: _int(json['createdAt']),
        eventId: _string(json['eventId']),
      );
  final String subjectPubkey;
  final String labelerPubkey;
  final String namespace;
  final String value;
  final String reason;
  final int createdAt;
  final String eventId;
}

@immutable
class NetworkReport {
  const NetworkReport({
    required this.label,
    required this.trusted,
    required this.agreeVoters,
    required this.disagreeVoters,
  });
  factory NetworkReport.fromJson(Map<String, Object?> json) => NetworkReport(
    label: PersonReportLabel.fromJson(_map(json['label'])),
    trusted: json['trusted'] == true,
    agreeVoters: _list(
      json['agreeVoters'],
    ).map((row) => NetworkPerson.fromJson(_map(row))).toList(growable: false),
    disagreeVoters: _list(
      json['disagreeVoters'],
    ).map((row) => NetworkPerson.fromJson(_map(row))).toList(growable: false),
  );
  final PersonReportLabel label;
  final bool trusted;
  final List<NetworkPerson> agreeVoters;
  final List<NetworkPerson> disagreeVoters;
}

@immutable
class NetworkListCitation {
  const NetworkListCitation({
    required this.author,
    required this.listId,
    required this.listName,
    required this.reportEventId,
    required this.value,
    required this.trustedCurator,
    required this.subscribed,
  });
  factory NetworkListCitation.fromJson(Map<String, Object?> json) =>
      NetworkListCitation(
        author: _string(json['author']),
        listId: _string(json['listId']),
        listName: _string(json['listName']),
        reportEventId: _string(json['reportEventId']),
        value: _string(json['value']),
        trustedCurator: json['trustedCurator'] == true,
        subscribed: json['subscribed'] == true,
      );
  final String author;
  final String listId;
  final String listName;
  final String reportEventId;
  final String value;
  final bool trustedCurator;
  final bool subscribed;
}

@immutable
class NetworkContext {
  const NetworkContext({
    required this.pubkey,
    required this.firstSeen,
    required this.followers,
    required this.vouchers,
    required this.observedAttestationCount,
    required this.trustedAttestationCount,
    required this.trustedAttesters,
    required this.reports,
    required this.listCitations,
    required this.listException,
  });
  factory NetworkContext.fromJson(Map<String, Object?> json) => NetworkContext(
    pubkey: _string(json['pubkey']),
    firstSeen: _int(json['firstSeen']),
    followers: _list(
      json['followers'],
    ).map((row) => NetworkPerson.fromJson(_map(row))).toList(growable: false),
    vouchers: _list(
      json['vouchers'],
    ).map((row) => NetworkPerson.fromJson(_map(row))).toList(growable: false),
    observedAttestationCount: _int(json['observedAttestationCount']),
    trustedAttestationCount: _int(json['trustedAttestationCount']),
    trustedAttesters: _list(
      json['trustedAttesters'],
    ).map((row) => NetworkPerson.fromJson(_map(row))).toList(growable: false),
    reports: _list(
      json['reports'],
    ).map((row) => NetworkReport.fromJson(_map(row))).toList(growable: false),
    listCitations: _list(json['listCitations'])
        .map((row) => NetworkListCitation.fromJson(_map(row)))
        .toList(growable: false),
    listException: json['listException'] == true,
  );
  final String pubkey;
  final int firstSeen;
  final List<NetworkPerson> followers;
  final List<NetworkPerson> vouchers;
  final int observedAttestationCount;
  final int trustedAttestationCount;
  final List<NetworkPerson> trustedAttesters;
  final List<NetworkReport> reports;
  final List<NetworkListCitation> listCitations;
  final bool listException;

  List<NetworkReport> get trustedReports =>
      reports.where((report) => report.trusted).toList(growable: false);
  List<NetworkListCitation> get subscribedCitations => listCitations
      .where((citation) => citation.subscribed)
      .toList(growable: false);
  bool get hasEvidence =>
      firstSeen > 0 ||
      followers.isNotEmpty ||
      vouchers.isNotEmpty ||
      trustedAttestationCount > 0 ||
      trustedReports.isNotEmpty ||
      listCitations.isNotEmpty;
}

@immutable
class CuratedListEntry {
  const CuratedListEntry({
    required this.author,
    required this.listId,
    required this.reportEventId,
    required this.subjectPubkey,
    required this.value,
    required this.proposalEventId,
    required this.note,
    required this.addedAt,
    required this.reviewAt,
  });
  factory CuratedListEntry.fromJson(Map<String, Object?> json) =>
      CuratedListEntry(
        author: _string(json['author']),
        listId: _string(json['listId']),
        reportEventId: _string(json['reportEventId']),
        subjectPubkey: _string(json['subjectPubkey']),
        value: _string(json['value']),
        proposalEventId: _string(json['proposalEventId']),
        note: _string(json['note']),
        addedAt: _int(json['addedAt']),
        reviewAt: _int(json['reviewAt']),
      );
  final String author;
  final String listId;
  final String reportEventId;
  final String subjectPubkey;
  final String value;
  final String proposalEventId;
  final String note;
  final int addedAt;
  final int reviewAt;
}

@immutable
class CuratedList {
  const CuratedList({
    required this.author,
    required this.listId,
    required this.name,
    required this.scope,
    required this.policy,
    required this.forkedFrom,
    required this.revisionEventId,
    required this.updatedAt,
    required this.entries,
    required this.subscription,
  });
  factory CuratedList.fromJson(Map<String, Object?> json) => CuratedList(
    author: _string(json['author']),
    listId: _string(json['listId']),
    name: _string(json['name']),
    scope: _string(json['scope']),
    policy: _string(json['policy']),
    forkedFrom: _string(json['forkedFrom']),
    revisionEventId: _string(json['revisionEventId']),
    updatedAt: _int(json['updatedAt']),
    entries: _list(json['entries'])
        .map((row) => CuratedListEntry.fromJson(_map(row)))
        .toList(growable: false),
    subscription: _string(json['subscription']),
  );
  final String author;
  final String listId;
  final String name;
  final String scope;
  final String policy;
  final String forkedFrom;
  final String revisionEventId;
  final int updatedAt;
  final List<CuratedListEntry> entries;
  final String subscription;
}

@immutable
class CuratedListRevision {
  const CuratedListRevision({
    required this.eventId,
    required this.parentRevision,
    required this.createdAt,
    required this.entries,
  });
  factory CuratedListRevision.fromJson(Map<String, Object?> json) =>
      CuratedListRevision(
        eventId: _string(json['eventId']),
        parentRevision: _string(json['parentRevision']),
        createdAt: _int(json['createdAt']),
        entries: _list(json['entries'])
            .map((row) => CuratedListEntry.fromJson(_map(row)))
            .toList(growable: false),
      );
  final String eventId;
  final String parentRevision;
  final int createdAt;
  final List<CuratedListEntry> entries;
}

@immutable
class ModerationProposal {
  const ModerationProposal({
    required this.eventId,
    required this.author,
    required this.listAuthor,
    required this.listId,
    required this.reportEventId,
    required this.subjectPubkey,
    required this.action,
    required this.reason,
    required this.createdAt,
  });
  factory ModerationProposal.fromJson(Map<String, Object?> json) =>
      ModerationProposal(
        eventId: _string(json['eventId']),
        author: _string(json['author']),
        listAuthor: _string(json['listAuthor']),
        listId: _string(json['listId']),
        reportEventId: _string(json['reportEventId']),
        subjectPubkey: _string(json['subjectPubkey']),
        action: _string(json['action']),
        reason: _string(json['reason']),
        createdAt: _int(json['createdAt']),
      );
  final String eventId;
  final String author;
  final String listAuthor;
  final String listId;
  final String reportEventId;
  final String subjectPubkey;
  final String action;
  final String reason;
  final int createdAt;
}

@immutable
class ModerationDecision {
  const ModerationDecision({
    required this.eventId,
    required this.proposalId,
    required this.curator,
    required this.accept,
    required this.note,
    required this.createdAt,
  });
  factory ModerationDecision.fromJson(Map<String, Object?> json) =>
      ModerationDecision(
        eventId: _string(json['eventId']),
        proposalId: _string(json['proposalId']),
        curator: _string(json['curator']),
        accept: json['accept'] == true,
        note: _string(json['note']),
        createdAt: _int(json['createdAt']),
      );
  final String eventId;
  final String proposalId;
  final String curator;
  final bool accept;
  final String note;
  final int createdAt;
}

@immutable
class CuratedListProposal {
  const CuratedListProposal({required this.proposal, this.decision});
  factory CuratedListProposal.fromJson(Map<String, Object?> json) =>
      CuratedListProposal(
        proposal: ModerationProposal.fromJson(_map(json['proposal'])),
        decision: json['decision'] is Map
            ? ModerationDecision.fromJson(_map(json['decision']))
            : null,
      );
  final ModerationProposal proposal;
  final ModerationDecision? decision;
}

@immutable
class CuratedListDetail {
  const CuratedListDetail({
    required this.list,
    required this.revisions,
    required this.proposals,
  });
  factory CuratedListDetail.fromJson(Map<String, Object?> json) =>
      CuratedListDetail(
        list: CuratedList.fromJson(_map(json['list'])),
        revisions: _list(json['revisions'])
            .map((row) => CuratedListRevision.fromJson(_map(row)))
            .toList(growable: false),
        proposals: _list(json['proposals'])
            .map((row) => CuratedListProposal.fromJson(_map(row)))
            .toList(growable: false),
      );
  final CuratedList list;
  final List<CuratedListRevision> revisions;
  final List<CuratedListProposal> proposals;
}

@immutable
class LabelDefinition {
  const LabelDefinition({
    required this.author,
    required this.value,
    required this.displayName,
    required this.description,
    required this.targets,
    required this.evidenceGuidance,
    required this.effect,
    required this.tagScopes,
    required this.revisionEventId,
    required this.updatedAt,
  });
  factory LabelDefinition.fromJson(Map<String, Object?> json) =>
      LabelDefinition(
        author: _string(json['author']),
        value: _string(json['value']),
        displayName: _string(json['displayName']),
        description: _string(json['description']),
        targets: _list(json['targets']).map(_string).toList(growable: false),
        evidenceGuidance: _string(json['evidenceGuidance']),
        effect: _string(json['effect']),
        tagScopes: _list(
          json['tagScopes'],
        ).map(_string).toList(growable: false),
        revisionEventId: _string(json['revisionEventId']),
        updatedAt: _int(json['updatedAt']),
      );
  final String author;
  final String value;
  final String displayName;
  final String description;
  final List<String> targets;
  final String evidenceGuidance;
  final String effect;
  final List<String> tagScopes;
  final String revisionEventId;
  final int updatedAt;
}

@immutable
class ReportEvidence {
  const ReportEvidence({required this.postId, required this.reason});
  factory ReportEvidence.fromJson(Map<String, Object?> json) => ReportEvidence(
    postId: _string(json['postId']),
    reason: _string(json['reason']),
  );
  final String postId;
  final String reason;
}

@immutable
class ReportDetail {
  const ReportDetail({
    required this.label,
    required this.agreeVoters,
    required this.disagreeVoters,
    required this.evidence,
    required this.responses,
    required this.proposals,
    required this.citations,
  });
  factory ReportDetail.fromJson(Map<String, Object?> json) => ReportDetail(
    label: PersonReportLabel.fromJson(_map(json['label'])),
    agreeVoters: _list(
      json['agreeVoters'],
    ).map(_string).toList(growable: false),
    disagreeVoters: _list(
      json['disagreeVoters'],
    ).map(_string).toList(growable: false),
    evidence: _list(
      json['evidence'],
    ).map((row) => ReportEvidence.fromJson(_map(row))).toList(growable: false),
    responses: _list(json['responses'])
        .map((row) => ModerationProposal.fromJson(_map(row)))
        .toList(growable: false),
    proposals: _list(json['proposals'])
        .map((row) => ModerationProposal.fromJson(_map(row)))
        .toList(growable: false),
    citations: _list(json['citations'])
        .map((row) => CuratedListEntry.fromJson(_map(row)))
        .toList(growable: false),
  );
  final PersonReportLabel label;
  final List<String> agreeVoters;
  final List<String> disagreeVoters;
  final List<ReportEvidence> evidence;
  final List<ModerationProposal> responses;
  final List<ModerationProposal> proposals;
  final List<CuratedListEntry> citations;
}

@immutable
class EffectPreferences {
  const EffectPreferences({required this.prefs, required this.scopes});
  factory EffectPreferences.fromJson(Map<String, Object?> json) {
    final rawScopes = _map(json['scopes']);
    return EffectPreferences(
      prefs: _map(
        json['prefs'],
      ).map((key, value) => MapEntry(key, _string(value))),
      scopes: rawScopes.map(
        (key, value) =>
            MapEntry(key, _list(value).map(_string).toList(growable: false)),
      ),
    );
  }
  final Map<String, String> prefs;
  final Map<String, List<String>> scopes;
}
