import 'package:flutter/material.dart';

class RedditComposeScreen extends StatelessWidget {
  const RedditComposeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Create post')),
      body: const Padding(
        padding: EdgeInsets.all(16.0),
        child: Column(
          children: <Widget>[
            TextField(decoration: InputDecoration(labelText: 'Title')),
            SizedBox(height: 12),
            TextField(
              maxLines: 8,
              decoration: InputDecoration(labelText: 'Body'),
            ),
            SizedBox(height: 12),
            TextField(
              decoration: InputDecoration(labelText: 'Link (optional)'),
            ),
          ],
        ),
      ),
    );
  }
}
