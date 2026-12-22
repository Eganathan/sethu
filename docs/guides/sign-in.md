# Sign-in and websites

One Firebase project serves all your sites. Sethu only checks its tokens.

1. In the Firebase console, turn on a sign-in method and copy the **Project ID**.
2. In Sethu, under **Connections**, **Sign-in**, save the ID, and list your websites, one per line:

   ```
   example.com
   *.example.com
   http://localhost:3000
   ```

3. Set a table to **Personal**.
4. In the web app:

   ```js
   const token = await auth.currentUser.getIdToken()
   await fetch('https://your-api/api/v1/blog/notes', {
     headers: { Authorization: `Bearer ${token}` },
   })
   ```

"Signed in" means any account in that Firebase project, from any of your sites.
The website list is enforced by browsers only: keys and sign-in are what
protect the data.
