class CreateDevices < ActiveRecord::Migration[7.1]
  def change
    create_table :devices do |t|
      t.string :name, null: false
      t.string :external_id, null: false
      t.string :secret_key, null: false
      t.integer :last_issued_counter, null: false, default: 0

      t.timestamps
    end
    add_index :devices, :external_id, unique: true
  end
end
