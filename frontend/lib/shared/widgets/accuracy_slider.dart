import 'package:flutter/material.dart';
import '../../shared/theme/app_theme.dart';

class AccuracySlider extends StatefulWidget {
  const AccuracySlider({
    super.key,
    required this.initialValue,
    required this.onChanged,
    required this.onSubmit,
  });

  final double initialValue;
  final ValueChanged<double> onChanged;
  final VoidCallback onSubmit;

  @override
  State<AccuracySlider> createState() => _AccuracySliderState();
}

class _AccuracySliderState extends State<AccuracySlider> {
  late double _currentValue;

  @override
  void initState() {
    super.initState();
    _currentValue = widget.initialValue;
  }

  @override
  Widget build(BuildContext context) {
    Color thumbColor;
    if (_currentValue >= 4) {
      thumbColor = HyfaeColors.accent;
    } else if (_currentValue >= 2.5) {
      thumbColor = HyfaeColors.amber;
    } else {
      thumbColor = HyfaeColors.red;
    }

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      decoration: BoxDecoration(
        color: HyfaeColors.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: thumbColor.withValues(alpha: 0.5), width: 1.0),
        boxShadow: [
          BoxShadow(
            color: thumbColor.withValues(alpha: 0.1),
            blurRadius: 8,
            spreadRadius: 2,
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: <Widget>[
              const Text('1 - Spam/False', style: TextStyle(color: HyfaeColors.red, fontSize: 10)),
              Text(
                '${_currentValue.toStringAsFixed(1)} Stars',
                style: TextStyle(
                  color: thumbColor,
                  fontSize: 14,
                  fontWeight: FontWeight.bold,
                ),
              ),
              const Text('5 - Insightful', style: TextStyle(color: HyfaeColors.accent, fontSize: 10)),
            ],
          ),
          SliderTheme(
            data: SliderTheme.of(context).copyWith(
              activeTrackColor: thumbColor,
              inactiveTrackColor: HyfaeColors.border,
              thumbColor: thumbColor,
              overlayColor: thumbColor.withValues(alpha: 0.2),
              trackHeight: 4.0,
            ),
            child: Slider(
              value: _currentValue,
              min: 1,
              max: 5,
              divisions: 8, // 0.5 increments
              onChanged: (val) {
                setState(() => _currentValue = val);
                widget.onChanged(val);
              },
              onChangeEnd: (val) {
                widget.onSubmit();
              },
            ),
          ),
        ],
      ),
    );
  }
}
