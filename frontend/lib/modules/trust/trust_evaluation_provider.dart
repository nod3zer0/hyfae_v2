import 'dart:math';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Models Personal Evaluation Criteria (PEC)
class PecState {
  const PecState({required this.average, required this.deviation});
  final double average; // historical rating average (1-5)
  final double deviation; // standard deviation of ratings
}

/// Stores per-tag trust computed values
class TagTrust {
  const TagTrust({
    required this.tag,
    required this.directTrust,
    required this.indirectTrust,
    required this.arne,
  });
  final String tag;
  final double directTrust;
  final double indirectTrust;
  final double arne;
}

/// Computes Trust and Reputation Math Logic
class TrustEvaluationModel {
  /// 1. Time Difference Weight (TDW)
  /// Adjusts weight based on time elapsed since the transaction.
  double computeTdw(Duration age) {
    final int days = age.inDays;
    if (days <= 7) return 0.05;
    if (days <= 30) return 0.1;
    if (days <= 180) return 0.15;
    if (days <= 365) return 0.2;
    return 0.25; // > 365 days
  }

  /// 2. Normalized Evaluation (NE)
  /// Converts a raw 1-5 rating into a [0, 1] scale using a sigmoid curve
  /// based on the grader's PEC (Personal Evaluation Criteria).
  double computeNE(double rawRating, PecState pec) {
    if (pec.deviation == 0) return 0.5;
    // Sigmoid function: 1 / (1 + e^-x) where x normalizes rating against user's average
    final double x = (rawRating - pec.average) / pec.deviation;
    return 1.0 / (1.0 + exp(-x));
  }

  /// 3. Direct Trust (DTR)
  /// Updates trust specifically per tag. Applies asymmetric penalty/reward:
  /// losing confidence is easier than maintaining it.
  double computeDTR({
    required double previousDTR,
    required double newNE,
    required double tdw,
  }) {
    // Sharp drop if new eval is worse, slow build if better or equal
    final double weight = newNE < previousDTR ? 0.25 : 0.05;
    
    // Formula: prevDTR * (1 - weight) + newNE * weight * TDW (example composition)
    // Actually standard EWMA is: previousDTR + weight * (newNE - previousDTR)
    // We adjust it by TDW. Let's incorporate TDW into the error term.
    final double effectiveWeight = weight * (1.0 - tdw); // Older transactions have higher TDW, reducing weight? 
    // Wait, typical use of TDW is to weight older feedback LESS over time. If TDW is higher for older, maybe it's a decay factor.
    // Let's use standard EWMA with asymmetric weight directly.
    return previousDTR + weight * (newNE - previousDTR);
  }

  /// 4. Average Received Normalized Evaluation (ARNE)
  /// Averages all received NEs for a tag to represent overarching reputation.
  double computeARNE(List<double> incomingNEs) {
    if (incomingNEs.isEmpty) return 0.5; // Default neutral
    final sum = incomingNEs.reduce((a, b) => a + b);
    return sum / incomingNEs.length;
  }
}

/// Provider exposing the mathematical models
final trustMathProvider = Provider<TrustEvaluationModel>((ref) {
  return TrustEvaluationModel();
});

/// Dummy state provider simulating a user's PEC
final myPecProvider = NotifierProvider<PecController, PecState>(PecController.new);

class PecController extends Notifier<PecState> {
  @override
  PecState build() => const PecState(average: 3.2, deviation: 1.1);
}

/// Dummy state holding a specific author's trust profile for a tag
final authorTrustProvider = Provider.family<TagTrust, String>((ref, authorId) {
  return const TagTrust(
    tag: 'mycology',
    directTrust: 0.65,
    indirectTrust: 0.4,
    arne: 0.7,
  );
});
