import 'package:flutter/material.dart';

class StoryComposeScreen extends StatefulWidget {
  const StoryComposeScreen({super.key});

  @override
  State<StoryComposeScreen> createState() => _StoryComposeScreenState();
}

class _StoryComposeScreenState extends State<StoryComposeScreen> {
  double _duration = 5;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Create story')),
      body: Padding(
        padding: const EdgeInsets.all(16.0),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            FilledButton.icon(
              onPressed: null,
              icon: Icon(Icons.camera_alt),
              label: Text('Pick media'),
            ),
            const SizedBox(height: 12),
            const TextField(
              maxLines: 3,
              decoration: InputDecoration(labelText: 'Text overlay'),
            ),
            const SizedBox(height: 16),
            Text('Duration: ${_duration.toStringAsFixed(0)}s'),
            Slider(
              min: 3,
              max: 15,
              divisions: 12,
              value: _duration,
              onChanged: (double value) => setState(() => _duration = value),
            ),
          ],
        ),
      ),
    );
  }
}
