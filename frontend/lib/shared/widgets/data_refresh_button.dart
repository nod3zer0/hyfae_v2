import 'package:flutter/material.dart';

/// Explicit refresh affordance for mouse, keyboard, and browser users.
/// Touch surfaces can expose the same action through pull-to-refresh.
class DataRefreshButton extends StatefulWidget {
  const DataRefreshButton({super.key, required this.onRefresh});

  final Future<void> Function() onRefresh;

  @override
  State<DataRefreshButton> createState() => _DataRefreshButtonState();
}

class _DataRefreshButtonState extends State<DataRefreshButton> {
  bool _refreshing = false;

  Future<void> _run() async {
    if (_refreshing) return;
    setState(() => _refreshing = true);
    try {
      await widget.onRefresh();
    } finally {
      if (mounted) setState(() => _refreshing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: MaterialLocalizations.of(context).refreshIndicatorSemanticLabel,
      onPressed: _refreshing ? null : _run,
      icon: _refreshing
          ? const SizedBox(
              width: 18,
              height: 18,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : const Icon(Icons.refresh, size: 20),
    );
  }
}
