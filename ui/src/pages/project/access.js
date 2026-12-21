// Who may reach a table besides you and the project's keys.
export const access = {
  private: { label: 'Private', text: 'Only you and this project’s keys can read and write.' },
  personal: { label: 'Personal', text: 'A signed-in person reads and writes only their own rows.' },
  shared: { label: 'Shared', text: 'Any signed-in person reads every row. Only you and keys can write.' },
  public: { label: 'Public', text: 'Anyone on the internet can read every row. Only you and keys can write.' },
}
