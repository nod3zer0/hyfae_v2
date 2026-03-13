import 'package:flutter/material.dart';

class TwitterComposeScreen extends StatelessWidget {
  const TwitterComposeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Compose')),
      body: const Padding(
        padding: EdgeInsets.all(16.0),
        child: Column(
          children: <Widget>[
            TextField(
              maxLines: 6,
              decoration: InputDecoration(hintText: 'What is happening?'),
            ),
            SizedBox(height: 12),
            TextField(
              decoration: InputDecoration(hintText: 'Tags (comma separated)'),
            ),
          ],
        ),
      ),
    );
  }
}
