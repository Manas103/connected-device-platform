class CreateAccessTokens < ActiveRecord::Migration[7.1]
  def change
    create_table :access_tokens do |t|
      t.references :application, null: false, foreign_key: true
      t.string :token_digest, null: false
      t.string :scopes, null: false, default: ""
      t.datetime :expires_at, null: false
      t.datetime :revoked_at

      t.timestamps
    end
    add_index :access_tokens, :token_digest, unique: true
  end
end
