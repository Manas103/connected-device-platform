class CreateApplications < ActiveRecord::Migration[7.1]
  def change
    create_table :applications do |t|
      t.string :name, null: false
      t.string :client_id, null: false
      t.string :client_secret_digest, null: false

      t.timestamps
    end
    add_index :applications, :client_id, unique: true
  end
end
